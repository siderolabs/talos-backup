// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package azure_test

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos-backup/pkg/azure"
	buconfig "github.com/siderolabs/talos-backup/pkg/config"
)

func TestCreateClientRequiresAccount(t *testing.T) {
	_, err := azure.CreateClient(&buconfig.ServiceConfig{})
	require.ErrorContains(t, err, "AZURE_STORAGE_ACCOUNT or AZURE_STORAGE_ENDPOINT is required")

	_, err = azure.CreateClient(&buconfig.ServiceConfig{
		AzureStorageEndpoint: "http://127.0.0.1:10000/account",
		AzureStorageKey:      base64.StdEncoding.EncodeToString([]byte("key")),
	})
	require.ErrorContains(t, err, "AZURE_STORAGE_ACCOUNT is required with AZURE_STORAGE_KEY")
}

func TestPushSnapshot(t *testing.T) {
	t.Chdir(t.TempDir())

	require.NoError(t, os.WriteFile("snap.db", []byte("snapshot"), 0o600))

	var (
		req  *http.Request
		body []byte
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req = r
		body, _ = io.ReadAll(r.Body) //nolint:errcheck

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)

	client, err := azure.CreateClient(&buconfig.ServiceConfig{
		AzureStorageAccount:  "account",
		AzureStorageEndpoint: srv.URL + "/account",
		AzureStorageKey:      base64.StdEncoding.EncodeToString([]byte("key")),
	})
	require.NoError(t, err)

	blobName, size, err := azure.PushSnapshot(t.Context(), client, "container", "prefix", "snap.db")
	require.NoError(t, err)
	require.Equal(t, "prefix/snap.db", blobName)
	require.EqualValues(t, len("snapshot"), size)

	require.Equal(t, http.MethodPut, req.Method)
	require.Equal(t, "/account/container/prefix/snap.db", req.URL.Path)
	require.Equal(t, "BlockBlob", req.Header.Get("X-Ms-Blob-Type"))
	require.Equal(t, "application/octet-stream", req.Header.Get("X-Ms-Blob-Content-Type"))
	require.True(t, strings.HasPrefix(req.Header.Get("Authorization"), "SharedKey account:"))
	require.Equal(t, "snapshot", string(body))
}

func TestPushSnapshotWithSAS(t *testing.T) {
	t.Chdir(t.TempDir())

	require.NoError(t, os.WriteFile("snap.db", []byte("snapshot"), 0o600))

	var req *http.Request

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req = r

		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)

	client, err := azure.CreateClient(&buconfig.ServiceConfig{
		AzureStorageAccount:  "account",
		AzureStorageEndpoint: srv.URL + "/account",
		AzureStorageSAS:      "?sv=2025-01-05&sr=c&sp=racwdl&sig=abc",
	})
	require.NoError(t, err)

	_, _, err = azure.PushSnapshot(t.Context(), client, "container", "prefix", "snap.db")
	require.NoError(t, err)

	require.Equal(t, "/account/container/prefix/snap.db", req.URL.Path)
	require.Equal(t, "abc", req.URL.Query().Get("sig"))
	require.Equal(t, "c", req.URL.Query().Get("sr"))
	require.Empty(t, req.Header.Get("Authorization"))
}

func TestCreateClientSASRejectsEndpointQuery(t *testing.T) {
	_, err := azure.CreateClient(&buconfig.ServiceConfig{
		AzureStorageEndpoint: "https://account.blob.core.windows.net/?sv=1",
		AzureStorageSAS:      "sig=abc",
	})
	require.ErrorContains(t, err, "must not have a query string")
}
