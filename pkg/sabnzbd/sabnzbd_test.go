// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sabnzbd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_AddFromUrl(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantIDs []string
		wantErr string
	}{
		{name: "added", status: http.StatusOK, body: `{"status":true,"nzo_ids":["SABnzbd_nzo_abc"]}`, wantIDs: []string{"SABnzbd_nzo_abc"}},
		{name: "added without ids", status: http.StatusOK, body: `{"status":true}`},
		{name: "error message", status: http.StatusOK, body: `{"status":false,"error":"expects one parameter"}`, wantErr: "sabnzbd returned error: expects one parameter"},
		{name: "false status without message", status: http.StatusOK, body: `{"status":false,"nzo_ids":[]}`, wantErr: "sabnzbd did not add the nzb"},
		{name: "true status with null id", status: http.StatusOK, body: `{"status":true,"nzo_ids":[null]}`, wantErr: "sabnzbd did not add the nzb"},
		{name: "wrong api key", status: http.StatusForbidden, body: `API Key Incorrect`, wantErr: "sabnzbd returned status 403"},
		{name: "json error from a proxy", status: http.StatusUnauthorized, body: `{"message":"unauthorized"}`, wantErr: "sabnzbd returned status 401"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/api", r.URL.Path)
				assert.Equal(t, "addurl", r.URL.Query().Get("mode"))
				assert.Equal(t, "https://example.org/file.nzb", r.URL.Query().Get("name"))
				assert.Equal(t, "tv", r.URL.Query().Get("cat"))

				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			client := New(Options{Addr: srv.URL, ApiKey: "key"})

			res, err := client.AddFromUrl(t.Context(), AddNzbRequest{Url: "https://example.org/file.nzb", Category: "tv"})
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				assert.Nil(t, res)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantIDs, res.NzoIDs)
		})
	}
}
