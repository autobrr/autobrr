// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package jsonrpc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func secretEndpoint(serverURL string) string {
	return strings.Replace(serverURL, "://", "://user:secret@", 1) + "/secret/jsonrpc?token=secret"
}

func TestClient_ErrorsDoNotContainSecrets(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			defer srv.Close()

			_, err := NewClient(secretEndpoint(srv.URL)).Call("method")
			assert.ErrorContains(t, err, "rpc call method() on "+srv.URL+" status code")
			assert.NotContains(t, err.Error(), "secret")
		})
	}

	t.Run("connection error", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()

		_, err := NewClient(secretEndpoint(srv.URL)).Call("method")
		assert.ErrorContains(t, err, "error during rpc http request")
		assert.NotContains(t, err.Error(), "secret")
	})

	t.Run("invalid url", func(t *testing.T) {
		_, err := NewClient("http://localhost/secret%zz?token=secret").Call("method")
		assert.ErrorContains(t, err, "error creating request")
		assert.NotContains(t, err.Error(), "secret")
	})
}
