// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package termination provides methods for writing the Kubernetes termination message.
package termination

import (
	"encoding/json"
	"errors"
	"os"
)

// MessagePath is the default Kubernetes termination message path.
const MessagePath = "/dev/termination-log"

// Message is the outcome of a backup run, Error is only set on failure.
type Message struct {
	Key             string `json:"key,omitempty"`
	Error           string `json:"error,omitempty"`
	Size            int64  `json:"size,omitempty"`
	EtcdSize        int64  `json:"etcdSize,omitempty"`
	DurationSeconds int64  `json:"durationSeconds"`
}

// Write writes m as JSON to the file at path and does nothing if the file does not exist.
func Write(path string, m Message) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = f.Write(data)

	return errors.Join(err, f.Close())
}
