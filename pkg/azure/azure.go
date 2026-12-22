// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package azure provides functions for pushing a file to Azure Blob Storage.
package azure

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"

	buconfig "github.com/siderolabs/talos-backup/pkg/config"
)

// CreateClient returns an Azure Blob Storage client for the configured storage account.
//
// The service URL is `AZURE_STORAGE_ENDPOINT` when set, else `https://<AZURE_STORAGE_ACCOUNT>.blob.core.windows.net/`.
// With `AZURE_STORAGE_KEY` the client authenticates with the account shared key. With `AZURE_STORAGE_SAS`
// it appends the shared access signature to every request. Otherwise it uses the default Azure credential
// chain: service principal environment variables (`AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`,
// `AZURE_TENANT_ID`), workload identity or managed identity.
func CreateClient(svcConf *buconfig.ServiceConfig) (*azblob.Client, error) {
	serviceURL := svcConf.AzureStorageEndpoint
	if serviceURL == "" {
		if svcConf.AzureStorageAccount == "" {
			return nil, errors.New("AZURE_STORAGE_ACCOUNT or AZURE_STORAGE_ENDPOINT is required with the azure storage backend")
		}

		serviceURL = fmt.Sprintf("https://%s.blob.core.windows.net/", svcConf.AzureStorageAccount)
	}

	var (
		client *azblob.Client
		auth   string
		err    error
	)

	if svcConf.AzureStorageKey != "" {
		if svcConf.AzureStorageAccount == "" {
			return nil, errors.New("AZURE_STORAGE_ACCOUNT is required with AZURE_STORAGE_KEY")
		}

		cred, credErr := azblob.NewSharedKeyCredential(svcConf.AzureStorageAccount, svcConf.AzureStorageKey)
		if credErr != nil {
			return nil, fmt.Errorf("failed to create Azure shared key credential: %w", credErr)
		}

		client, err = azblob.NewClientWithSharedKeyCredential(serviceURL, cred, nil)
		auth = "shared key"
	} else if svcConf.AzureStorageSAS != "" {
		sasURL, sasErr := withSAS(serviceURL, svcConf.AzureStorageSAS)
		if sasErr != nil {
			return nil, sasErr
		}

		client, err = azblob.NewClientWithNoCredential(sasURL, nil)
		auth = "shared access signature"
	} else {
		cred, credErr := azidentity.NewDefaultAzureCredential(nil)
		if credErr != nil {
			return nil, fmt.Errorf("failed to create Azure credential: %w", credErr)
		}

		client, err = azblob.NewClient(serviceURL, cred, nil)
		auth = "default credential chain"
	}

	if err != nil {
		return nil, fmt.Errorf("failed to create Azure Blob client: %w", err)
	}

	log.Printf("Azure Blob client created for endpoint: %q, auth: %s", serviceURL, auth)

	return client, nil
}

// withSAS returns the service URL with the shared access signature as its query string.
func withSAS(serviceURL, sas string) (string, error) {
	u, err := url.Parse(serviceURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse Azure service URL %q: %w", serviceURL, err)
	}

	if u.RawQuery != "" {
		return "", errors.New("AZURE_STORAGE_ENDPOINT must not have a query string when AZURE_STORAGE_SAS is set")
	}

	u.RawQuery = strings.TrimPrefix(sas, "?")

	return u.String(), nil
}

// PushSnapshot uploads the given file as a block blob into the container and returns its blob name and size.
func PushSnapshot(ctx context.Context, client *azblob.Client, container, prefix, snapPath string) (blobName string, size int64, err error) {
	f, err := os.Open(snapPath)
	if err != nil {
		return "", 0, err
	}

	closeOnce := sync.OnceValue(f.Close)
	defer closeOnce() //nolint:errcheck

	info, err := f.Stat()
	if err != nil {
		return "", 0, fmt.Errorf("failed to stat snapshot file: %w", err)
	}

	blobName = fmt.Sprintf("%s/%s", prefix, snapPath)

	log.Printf("Uploading %s to container %s with blob name %s", snapPath, container, blobName)

	contentType := "application/octet-stream"

	_, err = client.UploadFile(ctx, container, blobName, f, &azblob.UploadFileOptions{
		HTTPHeaders: &blob.HTTPHeaders{BlobContentType: &contentType},
	})
	if err != nil {
		return "", 0, fmt.Errorf("failed to upload %q snapshot to azure blob storage: %w", snapPath, err)
	}

	if err = closeOnce(); err != nil {
		return "", 0, fmt.Errorf("failed to close snapshot file %q: %w", snapPath, err)
	}

	return blobName, info.Size(), nil
}
