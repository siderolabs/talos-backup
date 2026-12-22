// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package service provides methods for the etcd snapshot service.
package service

import (
	"context"
	"fmt"
	"os"

	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	talosconfig "github.com/siderolabs/talos/pkg/machinery/client/config"

	"github.com/siderolabs/talos-backup/pkg/azure"
	"github.com/siderolabs/talos-backup/pkg/compression"
	"github.com/siderolabs/talos-backup/pkg/config"
	"github.com/siderolabs/talos-backup/pkg/encryption"
	"github.com/siderolabs/talos-backup/pkg/s3"
	"github.com/siderolabs/talos-backup/pkg/talos"
	"github.com/siderolabs/talos-backup/pkg/util"
)

// Result holds the object key, its stored size and the etcd snapshot size of a backup.
type Result struct {
	Key      string
	Size     int64
	EtcdSize int64
}

// BackupSnapshot takes a snapshot of etcd, encrypts it or not and uploads it to the storage backend (S3 or Azure Blob).
func BackupSnapshot(
	ctx context.Context,
	serviceConfig *config.ServiceConfig,
	talosConfig *talosconfig.Config,
	talosClient *talosclient.Client,
	enableCompression bool,
	disableEncryption bool,
) (Result, error) {
	clusterName := serviceConfig.ClusterName
	if clusterName == "" {
		clusterName = talosConfig.Context
	}

	snapshotPath, err := talos.TakeEtcdSnapshot(ctx, talosClient, clusterName)
	if err != nil {
		return Result{}, fmt.Errorf("failed to take etcd snapshot: %w", err)
	}

	defer util.CleanupFile(snapshotPath)

	snapshotInfo, err := os.Stat(snapshotPath)
	if err != nil {
		return Result{}, fmt.Errorf("failed to stat etcd snapshot: %w", err)
	}

	if enableCompression {
		compressedFileName, compressionErr := compression.CompressFile(snapshotPath)
		if compressionErr != nil {
			return Result{}, fmt.Errorf("failed to compress etcd snapshot: %w", compressionErr)
		}

		defer util.CleanupFile(compressedFileName)

		snapshotPath = compressedFileName
	}

	if !disableEncryption {
		encryptedFileName, encryptionErr := encryption.EncryptFile(snapshotPath, serviceConfig.AgeRecipientPublicKey)
		if encryptionErr != nil {
			return Result{}, fmt.Errorf("failed to encrypt etcd snapshot: %w", encryptionErr)
		}

		defer util.CleanupFile(encryptedFileName)

		snapshotPath = encryptedFileName
	}

	prefix := serviceConfig.S3Prefix
	if prefix == "" {
		prefix = clusterName
	}

	key, size, err := pushSnapshot(ctx, serviceConfig, prefix, snapshotPath)
	if err != nil {
		snapshotType := "snapshot"

		if !disableEncryption {
			snapshotType = "encrypted snapshot"
		}

		return Result{}, fmt.Errorf("failed to push %s: %w", snapshotType, err)
	}

	return Result{Key: key, Size: size, EtcdSize: snapshotInfo.Size()}, nil
}

// pushSnapshot uploads the snapshot to the configured storage backend and returns its object key and size.
func pushSnapshot(ctx context.Context, serviceConfig *config.ServiceConfig, prefix, snapshotPath string) (string, int64, error) {
	switch serviceConfig.StorageBackend {
	case config.StorageBackendS3:
		client, err := s3.CreateClientWithCustomEndpoint(ctx, serviceConfig)
		if err != nil {
			return "", 0, fmt.Errorf("failed to create S3 client: %w", err)
		}

		return s3.PushSnapshot(ctx, config.S3Info{Bucket: serviceConfig.Bucket}, client, prefix, snapshotPath)
	case config.StorageBackendAzure:
		client, err := azure.CreateClient(serviceConfig)
		if err != nil {
			return "", 0, fmt.Errorf("failed to create Azure Blob client: %w", err)
		}

		return azure.PushSnapshot(ctx, client, serviceConfig.Bucket, prefix, snapshotPath)
	default:
		return "", 0, fmt.Errorf("unknown STORAGE_BACKEND %q, expected %q or %q",
			serviceConfig.StorageBackend, config.StorageBackendS3, config.StorageBackendAzure)
	}
}
