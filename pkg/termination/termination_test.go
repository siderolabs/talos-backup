// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package termination_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos-backup/pkg/termination"
)

// write writes m to an existing file and returns its content.
func write(t *testing.T, m termination.Message) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "termination-log")

	// the kubelet creates the file, old content must not survive
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", 200)), 0o644))
	require.NoError(t, termination.Write(path, m))

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

func TestWrite(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
		msg  termination.Message
	}{
		{
			name: "success",
			msg:  termination.Message{Key: "c/c.snap", Size: 2, EtcdSize: 3, DurationSeconds: 4},
			want: `{"key":"c/c.snap","size":2,"etcdSize":3,"durationSeconds":4}`,
		},
		{
			name: "failure",
			msg:  termination.Message{Error: "failed to take etcd snapshot: boom"},
			want: `{"error":"failed to take etcd snapshot: boom","durationSeconds":0}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, write(t, tc.msg))
		})
	}
}

func TestWriteSkipsMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "termination-log")

	require.NoError(t, termination.Write(path, termination.Message{DurationSeconds: 1}))

	_, err := os.Stat(path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestWriteReportsOtherErrors(t *testing.T) {
	require.Error(t, termination.Write(t.TempDir(), termination.Message{DurationSeconds: 1}))
}
