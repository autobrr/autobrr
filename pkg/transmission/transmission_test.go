// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package transmission

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/autobrr/autobrr/pkg/sharedhttp"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTLSServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"success","arguments":{}}`))
	}))
	t.Cleanup(server.Close)

	return server
}

func TestTLSSkipVerifyDoesNotAffectSharedTransport(t *testing.T) {
	server := newTLSServer(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	skipVerify := &http.Client{Transport: &customTransport{TLSSkipVerify: true}}
	res, err := skipVerify.Do(req)
	require.NoError(t, err)
	sharedhttp.DrainAndClose(res)

	shared := &http.Client{Transport: sharedhttp.Transport}
	res, err = shared.Do(req)
	if err == nil {
		sharedhttp.DrainAndClose(res)
	}
	assert.ErrorContains(t, err, "certificate")
}

func TestNewVerifiesTLSByDefault(t *testing.T) {
	server := newTLSServer(t)

	endpoint, err := url.Parse(server.URL)
	require.NoError(t, err)

	client, err := New(endpoint, &Config{})
	require.NoError(t, err)

	_, _, _, err = client.RPCVersion(t.Context())
	assert.ErrorContains(t, err, "certificate")
}

func TestClient_SetSequentialDownload(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		result  string
		wantErr string
	}{
		{name: "success", status: http.StatusOK, result: "success"},
		{name: "rpc_error", status: http.StatusOK, result: "invalid argument", wantErr: "torrent-set failed: invalid argument"},
		{name: "unauthorized", status: http.StatusUnauthorized, wantErr: "unexpected status code: 401"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodies []map[string]any

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(sessionIDHeader) != "mock-session" {
					w.Header().Set(sessionIDHeader, "mock-session")
					w.WriteHeader(http.StatusConflict)
					return
				}

				var body map[string]any
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				bodies = append(bodies, body)

				w.WriteHeader(tt.status)
				assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"result": tt.result}))
			}))
			t.Cleanup(server.Close)

			endpoint, err := url.Parse(server.URL)
			require.NoError(t, err)

			client, err := New(endpoint, &Config{})
			require.NoError(t, err)

			err = client.SetSequentialDownload(t.Context(), 7)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, []map[string]any{{
				"method":    "torrent-set",
				"arguments": map[string]any{"ids": []any{float64(7)}, "sequential_download": true},
			}}, bodies)
		})
	}
}
