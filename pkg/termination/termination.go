// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package termination provides methods for writing the Kubernetes termination message.
package termination

import (
	"encoding/json"
	"errors"
	"os"
	"unicode/utf8"
)

// MessagePath is the default Kubernetes termination message path.
const MessagePath = "/dev/termination-log"

// MaxMessageSize is the number of bytes of a container's termination message the kubelet keeps.
const MaxMessageSize = 4096

// truncatedMarker is appended to an error cut short to fit in MaxMessageSize.
const truncatedMarker = "…"

// Message is the outcome of a backup run, Error is only set on failure.
type Message struct {
	Key             string `json:"key,omitempty"`
	Error           string `json:"error,omitempty"`
	Size            int64  `json:"size,omitempty"`
	EtcdSize        int64  `json:"etcdSize,omitempty"`
	DurationSeconds int64  `json:"durationSeconds"`
}

// Write writes m as JSON to the file at path and does nothing if the file does not exist.
//
// The error is cut short if needed, so that the JSON fits in MaxMessageSize and the kubelet does not truncate it.
func Write(path string, m Message) error {
	data, err := marshal(m)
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

// marshal encodes m as JSON, cutting m.Error short so that the result fits in MaxMessageSize.
//
// JSON escaping makes the encoded error up to 6 times longer than the error itself,
// so the longest prefix of the error that fits is found with a binary search.
func marshal(m Message) ([]byte, error) {
	data, err := json.Marshal(m)
	if err != nil || len(data) <= MaxMessageSize {
		return data, err
	}

	errMsg := m.Error

	fits := func(n int) (bool, error) {
		m.Error = truncate(errMsg, n)

		data, err := json.Marshal(m)

		return len(data) <= MaxMessageSize, err
	}

	// the prefix of length lo fits (or lo is 0), the prefix of length hi does not
	lo, hi := 0, len(errMsg)

	for lo+1 < hi {
		mid := lo + (hi-lo)/2

		ok, err := fits(mid)
		if err != nil {
			return nil, err
		}

		if ok {
			lo = mid
		} else {
			hi = mid
		}
	}

	m.Error = truncate(errMsg, lo)

	return json.Marshal(m)
}

// truncate returns the first n bytes of s, moved back to a rune boundary, followed by truncatedMarker.
func truncate(s string, n int) string {
	for n > 0 && n < len(s) && !utf8.RuneStart(s[n]) {
		n--
	}

	return s[:n] + truncatedMarker
}
