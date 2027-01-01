// Copyright (c) 2021 - 2027, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/downloader"
	"github.com/autobrr/autobrr/pkg/porla"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type porlaCall struct {
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

func TestService_runPorla_sequentialDownload(t *testing.T) {
	const magnet = "magnet:?xt=urn:btih:3f9aac158c7de8dfcab171ea58a17aabdf7fbc93"

	add := porlaCall{Method: "torrents.add", Params: map[string]any{"magnet_uri": magnet}}

	tests := []struct {
		name       string
		sequential bool
		want       []porlaCall
	}{
		{name: "disabled", sequential: false, want: []porlaCall{add}},
		{name: "enabled", sequential: true, want: []porlaCall{add, {
			Method: "torrents.properties.set",
			Params: map[string]any{
				"info_hash":  []any{"3f9aac158c7de8dfcab171ea58a17aabdf7fbc93", nil},
				"flags":      []any{"sequential_download"},
				"flags_mask": []any{"sequential_download"},
			},
		}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []porlaCall

			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var call porlaCall
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&call))
				calls = append(calls, call)

				w.Header().Set("Content-Type", "application/json")

				switch call.Method {
				case "torrents.add":
					w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"info_hash":["3f9aac158c7de8dfcab171ea58a17aabdf7fbc93",null],"session_id":1}}`))
				default:
					w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":null}`))
				}
			}))
			t.Cleanup(ts.Close)

			cfg := &domain.Downloader{ID: 1, Name: "porla", Type: domain.DownloaderTypePorla, Enabled: true, Host: ts.URL}
			client := porla.NewClient(porla.Config{Hostname: ts.URL, AuthToken: "mock-key"})
			s := &Service{
				log:           zerolog.Nop(),
				downloaderSvc: &fakeDownloaderService{instance: downloader.NewInstance(cfg, client)},
			}

			action := &domain.Action{ClientID: 1, SequentialDownload: tt.sequential}
			release := &domain.Release{TorrentName: "Test.Release-GROUP", MagnetURI: magnet}

			rejections, err := s.runPorla(t.Context(), action, release)
			require.NoError(t, err)
			assert.Empty(t, rejections)
			assert.Equal(t, tt.want, calls)
		})
	}
}
