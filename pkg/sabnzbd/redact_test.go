// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sabnzbd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClient_ErrorsDoNotContainSecrets(t *testing.T) {
	client := New(Options{Addr: "http://127.0.0.1:1", ApiKey: "secret"})

	_, err := client.AddFromUrl(t.Context(), AddNzbRequest{Url: "https://example.org/file.nzb?apikey=secret"})
	assert.ErrorContains(t, err, "127.0.0.1:1")
	assert.NotContains(t, err.Error(), "secret")

	_, err = client.Version(t.Context())
	assert.ErrorContains(t, err, "127.0.0.1:1")
	assert.NotContains(t, err.Error(), "secret")
}

func TestClient_InvalidHostErrorsDoNotContainSecrets(t *testing.T) {
	client := New(Options{Addr: "http://user:secret@localhost:bad/", ApiKey: "secret"})

	_, err := client.AddFromUrl(t.Context(), AddNzbRequest{Url: "https://example.org/file.nzb?apikey=secret"})
	assert.ErrorContains(t, err, "invalid port")
	assert.NotContains(t, err.Error(), "secret")

	_, err = client.Version(t.Context())
	assert.ErrorContains(t, err, "invalid port")
	assert.NotContains(t, err.Error(), "secret")
}
