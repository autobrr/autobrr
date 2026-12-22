// Copyright (c) 2021-2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

type mockIndexerRepo struct {
	useProxy bool
}

func (m *mockIndexerRepo) FindByID(_ context.Context, id int) (*domain.Indexer, error) {
	return &domain.Indexer{ID: int64(id), Identifier: "mock-feed", UseProxy: m.useProxy, ProxyID: 1}, nil
}

type mockProxyService struct {
	enabled bool
	addr    string
}

func (m *mockProxyService) FindByID(_ context.Context, id int64) (*domain.Proxy, error) {
	return &domain.Proxy{ID: id, Name: "mock-proxy", Enabled: m.enabled, Type: domain.ProxyTypeHTTP, Addr: m.addr}, nil
}

func TestDownloadService_ResolveMagnetURI(t *testing.T) {
	const magnetURI = "magnet:?xt=urn:btih:deadbeef"

	tests := []struct {
		name    string
		handler http.HandlerFunc
		// magnetURI on the release before resolving, %s is replaced with the test server url
		before string
		want   string
	}{
		{
			name:   "empty is left alone",
			before: "",
			want:   "",
		},
		{
			name:   "magnet is left alone",
			before: magnetURI,
			want:   magnetURI,
		},
		{
			name: "redirect to a magnet is followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, magnetURI, http.StatusFound)
			},
			before: "%s/dl/mock",
			want:   magnetURI,
		},
		{
			name: "magnet in the body is used",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, magnetURI+"\n")
			},
			before: "%s/dl/mock",
			want:   magnetURI,
		},
		{
			name: "a response that is not a magnet is discarded",
			handler: func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, "d8:announce20:https://fake-feed.come")
			},
			before: "%s/dl/mock",
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			magnet := tt.before

			if tt.handler != nil {
				srv := httptest.NewServer(tt.handler)
				defer srv.Close()

				magnet = strings.Replace(tt.before, "%s", srv.URL, 1)
			}

			svc := NewDownloadService(zerolog.New(io.Discard), &mockIndexerRepo{}, &mockProxyService{})

			rls := domain.NewRelease(domain.IndexerMinimal{ID: 1, Name: "Mock Feed", Identifier: "mock-feed"})
			rls.MagnetURI = magnet

			err := svc.ResolveMagnetURI(t.Context(), rls)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, rls.MagnetURI)
		})
	}
}

func TestDownloadService_ResolveMagnetURI_Proxy(t *testing.T) {
	const (
		directMagnet  = "magnet:?xt=urn:btih:direct"
		proxiedMagnet = "magnet:?xt=urn:btih:proxied"
	)

	tests := []struct {
		name         string
		proxyEnabled bool
		redirect     bool
		want         string
	}{
		{name: "enabled proxy is used", proxyEnabled: true, want: proxiedMagnet},
		{name: "redirect to a magnet through the proxy is followed", proxyEnabled: true, redirect: true, want: proxiedMagnet},
		{name: "disabled proxy is skipped", proxyEnabled: false, want: directMagnet},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, directMagnet)
			}))
			defer srv.Close()

			proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.redirect {
					http.Redirect(w, r, proxiedMagnet, http.StatusFound)
					return
				}

				io.WriteString(w, proxiedMagnet)
			}))
			defer proxySrv.Close()

			svc := NewDownloadService(zerolog.New(io.Discard), &mockIndexerRepo{useProxy: true}, &mockProxyService{enabled: tt.proxyEnabled, addr: proxySrv.URL})

			rls := domain.NewRelease(domain.IndexerMinimal{ID: 1, Name: "Mock Feed", Identifier: "mock-feed"})
			rls.MagnetURI = srv.URL + "/dl/mock"

			err := svc.ResolveMagnetURI(t.Context(), rls)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, rls.MagnetURI)
		})
	}
}

func TestRetryableRequest_ErrorsDoNotContainSecrets(t *testing.T) {
	const path = "/download/secret/file.torrent?passkey=secret"

	request := func(t *testing.T, baseURL string) error {
		t.Helper()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+path, nil)
		assert.NoError(t, err)

		return retryableRequest(http.DefaultClient, req, &domain.Release{TorrentName: "Some.Release", DownloadURL: baseURL + path})()
	}

	t.Run("connection error", func(t *testing.T) {
		err := request(t, "http://127.0.0.1:1")
		assert.ErrorContains(t, err, "127.0.0.1:1")
		assert.NotContains(t, err.Error(), "secret")
	})

	for _, status := range []int{401, 403, 404, 405, 429, 500, 502, 503, 504} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			defer srv.Close()

			err := request(t, srv.URL)
			assert.Error(t, err)
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}
