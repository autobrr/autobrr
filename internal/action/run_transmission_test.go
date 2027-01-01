// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/downloader"
	"github.com/autobrr/autobrr/pkg/transmission"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTransmissionServer answers the Transmission RPC calls used by runTransmission
// with a single tracker reporting seeders[n] on the n-th torrent-get (the last value repeats),
// and records every method it receives, the ids passed to torrent-remove
// and the paused argument of each torrent-add (nil when it was not sent).
func newTransmissionServer(t *testing.T, seeders []int64) (*httptest.Server, func() []string, func() []int64, func() []*bool) {
	t.Helper()

	var (
		m          sync.Mutex
		methods    []string
		removedIDs []int64
		addPaused  []*bool
		gets       int
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method    string `json:"method"`
			Tag       int    `json:"tag"`
			Arguments struct {
				IDs    []int64 `json:"ids"`
				Paused *bool   `json:"paused"`
			} `json:"arguments"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))

		m.Lock()
		methods = append(methods, req.Method)
		if req.Method == "torrent-remove" {
			removedIDs = append(removedIDs, req.Arguments.IDs...)
		}
		if req.Method == "torrent-add" {
			addPaused = append(addPaused, req.Arguments.Paused)
		}
		seederCount := seeders[min(gets, len(seeders)-1)]
		if req.Method == "torrent-get" {
			gets++
		}
		m.Unlock()

		var args any = map[string]any{}

		switch req.Method {
		case "torrent-add":
			args = map[string]any{"torrent-added": map[string]any{"id": 1, "hashString": "0123456789abcdef0123456789abcdef01234567", "name": "test"}}
		case "torrent-get":
			args = map[string]any{"torrents": []any{map[string]any{"trackerStats": []any{map[string]any{"seederCount": seederCount, "leecherCount": 0}}}}}
		}

		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"arguments": args, "result": "success", "tag": req.Tag}))
	}))
	t.Cleanup(ts.Close)

	calls := func() []string {
		m.Lock()
		defer m.Unlock()

		return methods
	}
	removed := func() []int64 {
		m.Lock()
		defer m.Unlock()

		return removedIDs
	}
	paused := func() []*bool {
		m.Lock()
		defer m.Unlock()

		return addPaused
	}

	return ts, calls, removed, paused
}

func newTransmissionTestService(t *testing.T, host string) *Service {
	t.Helper()

	endpoint, err := url.Parse(host)
	require.NoError(t, err)

	client, err := transmission.New(endpoint, &transmission.Config{})
	require.NoError(t, err)

	cfg := &domain.Downloader{ID: 1, Name: "transmission", Type: domain.DownloaderTypeTransmission, Enabled: true, Host: host}

	return &Service{
		log:           zerolog.Nop(),
		downloaderSvc: &fakeDownloaderService{instance: downloader.NewInstance(cfg, client)},
	}
}

func countMethod(methods []string, method string) int {
	n := 0
	for _, m := range methods {
		if m == method {
			n++
		}
	}

	return n
}

func TestService_runTransmission_reannounce(t *testing.T) {
	tests := []struct {
		name            string
		seeders         []int64 // seeder count per torrent-get
		deleteStalled   bool
		wantRejected    bool
		wantReannounces int
		wantRemovals    int
	}{
		{name: "stalled_delete", seeders: []int64{0}, deleteStalled: true, wantRejected: true, wantReannounces: 2, wantRemovals: 1},
		{name: "stalled_keep", seeders: []int64{0}, deleteStalled: false, wantRejected: false, wantReannounces: 2, wantRemovals: 0},
		{name: "working_tracker", seeders: []int64{5}, deleteStalled: true, wantRejected: false, wantReannounces: 0, wantRemovals: 0},
		// the tracker only reports seeders on the check that follows the last re-announce
		{name: "seeders_after_last_reannounce", seeders: []int64{0, 0, 5}, deleteStalled: true, wantRejected: false, wantReannounces: 2, wantRemovals: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts, methods, removedIDs, _ := newTransmissionServer(t, tt.seeders)
			svc := newTransmissionTestService(t, ts.URL)

			action := &domain.Action{
				Name:                  "transmission",
				Type:                  domain.ActionTypeTransmission,
				ClientID:              1,
				ReAnnounceInterval:    1,
				ReAnnounceMaxAttempts: 2,
				ReAnnounceDelete:      tt.deleteStalled,
			}
			release := &domain.Release{TorrentName: "test", MagnetURI: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}

			rejections, err := svc.runTransmission(context.Background(), action, release)
			require.NoError(t, err)

			if tt.wantRejected {
				if assert.Len(t, rejections, 1) {
					assert.Contains(t, rejections[0], "reannounce took too long")
				}
			} else {
				assert.Empty(t, rejections)
			}

			got := methods()
			assert.Equal(t, tt.wantReannounces, countMethod(got, "torrent-reannounce"), "torrent-reannounce calls: %v", got)
			assert.Equal(t, tt.wantRemovals, countMethod(got, "torrent-remove"), "torrent-remove calls: %v", got)
			if tt.wantRemovals > 0 {
				assert.Equal(t, []int64{1}, removedIDs(), "torrent-remove ids")
			}
		})
	}
}

// An unchecked "Add paused" must reach Transmission as paused=false: without it, Transmission
// uses its own start-added-torrents setting and can add the torrent stopped (#2882).
func TestService_runTransmission_paused(t *testing.T) {
	tests := []struct {
		name   string
		paused bool
	}{
		{name: "not_paused", paused: false},
		{name: "paused", paused: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ts, _, _, addPaused := newTransmissionServer(t, []int64{5})
			svc := newTransmissionTestService(t, ts.URL)

			action := &domain.Action{
				Name:           "transmission",
				Type:           domain.ActionTypeTransmission,
				ClientID:       1,
				Paused:         tt.paused,
				ReAnnounceSkip: true,
			}
			release := &domain.Release{TorrentName: "test", MagnetURI: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}

			rejections, err := svc.runTransmission(context.Background(), action, release)
			require.NoError(t, err)
			assert.Empty(t, rejections)

			assert.Equal(t, []*bool{new(tt.paused)}, addPaused())
		})
	}
}

func TestService_runTransmission_sequentialDownload(t *testing.T) {
	tests := []struct {
		name       string
		sequential bool
		want       []string
	}{
		{name: "disabled", sequential: false, want: []string{"torrent-add"}},
		{name: "enabled", sequential: true, want: []string{"torrent-add", "torrent-set"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, methods, _, _ := newTransmissionServer(t, []int64{5})
			svc := newTransmissionTestService(t, ts.URL)

			action := &domain.Action{ClientID: 1, SequentialDownload: tt.sequential, ReAnnounceSkip: true}
			release := &domain.Release{TorrentName: "test", MagnetURI: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}

			rejections, err := svc.runTransmission(t.Context(), action, release)
			require.NoError(t, err)
			assert.Empty(t, rejections)
			assert.Equal(t, tt.want, methods())
		})
	}
}

// The torrent is already added when the option is set, an error would send the release to the next filter as well.
func TestService_runTransmission_sequentialDownloadError(t *testing.T) {
	upstream, methods, _, _ := newTransmissionServer(t, []int64{5})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)

		if bytes.Contains(body, []byte("sequential_download")) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		r.Body = io.NopCloser(bytes.NewReader(body))
		upstream.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)

	svc := newTransmissionTestService(t, ts.URL)

	action := &domain.Action{ClientID: 1, SequentialDownload: true, ReAnnounceSkip: true}
	release := &domain.Release{TorrentName: "test", MagnetURI: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}

	rejections, err := svc.runTransmission(t.Context(), action, release)
	require.NoError(t, err)
	assert.Empty(t, rejections)
	assert.Equal(t, []string{"torrent-add"}, methods())
}
