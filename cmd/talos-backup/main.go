// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package main provides the command line interface for talos-backup.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	talosconfig "github.com/siderolabs/talos/pkg/machinery/client/config"

	"github.com/siderolabs/talos-backup/cmd/talos-backup/service"
	"github.com/siderolabs/talos-backup/pkg/config"
	"github.com/siderolabs/talos-backup/pkg/termination"
)

func run() (service.Result, error) {
	ctx := context.Background()

	serviceConfig := config.GetServiceConfig()

	talosConfig, err := talosconfig.Open("")
	if err != nil {
		return service.Result{}, fmt.Errorf("failed to get talosconfig: %w", err)
	}

	talosClient, err := talosclient.New(ctx, talosclient.WithConfig(talosConfig))
	if err != nil {
		return service.Result{}, fmt.Errorf("failed to create talos client: %w", err)
	}

	return service.BackupSnapshot(ctx, serviceConfig, talosConfig, talosClient, serviceConfig.EnableCompression, serviceConfig.DisableEncryption)
}

func main() {
	start := time.Now()

	res, err := run()

	msg := termination.Message{
		Key:             res.Key,
		Size:            res.Size,
		EtcdSize:        res.EtcdSize,
		DurationSeconds: int64(time.Since(start).Round(time.Second) / time.Second),
	}

	if err != nil {
		msg.Error = err.Error()
	}

	if writeErr := termination.Write(termination.MessagePath, msg); writeErr != nil {
		log.Printf("failed to write termination message: %v", writeErr)
	}

	if err != nil {
		log.Println(err)

		os.Exit(-1)
	}

	log.Printf("Backup completed in %ds, uploaded %s (%d bytes)", msg.DurationSeconds, res.Key, res.Size)
}
