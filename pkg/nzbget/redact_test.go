// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nzbget

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClient_ErrorsDoNotContainSecrets(t *testing.T) {
	for name, host := range map[string]string{
		"invalid host":     "http://user:secret@localhost:bad/secret",
		"connection error": "http://user:secret@127.0.0.1:1/secret",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New(Options{Host: host}).Version(t.Context())
			assert.Error(t, err)
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}
