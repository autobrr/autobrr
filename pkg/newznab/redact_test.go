// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package newznab

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClient_ErrorsDoNotContainSecrets(t *testing.T) {
	client := NewClient(Config{Host: "http://127.0.0.1:1/api?passkey=secret", ApiKey: "secret"})

	requests := map[string]func() error{
		"get":     func() error { _, err := client.get(t.Context(), url.Values{}); return err },
		"getCaps": func() error { _, err := client.getCaps(t.Context()); return err },
		"getData": func() error { _, err := client.getData(t.Context(), url.Values{}); return err },
	}

	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			err := request()
			assert.ErrorContains(t, err, "127.0.0.1:1")
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}
