// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/downloader"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

type redactDownloaderRepo struct {
	client *domain.Downloader
}

func (r redactDownloaderRepo) List(context.Context) ([]domain.Downloader, error) { return nil, nil }
func (r redactDownloaderRepo) FindByID(context.Context, int32) (*domain.Downloader, error) {
	return r.client, nil
}
func (r redactDownloaderRepo) Store(context.Context, *domain.Downloader) error  { return nil }
func (r redactDownloaderRepo) Update(context.Context, *domain.Downloader) error { return nil }
func (r redactDownloaderRepo) Delete(context.Context, int32) error              { return nil }

type redactDownloadService struct {
	err error
}

func (s redactDownloadService) DownloadRelease(_ context.Context, r *domain.Release) error {
	if s.err != nil {
		return s.err
	}

	r.TorrentDataRawBytes = []byte("d4:infod4:name1:aee")
	return nil
}
func (redactDownloadService) ResolveMagnetURI(context.Context, *domain.Release) error { return nil }

func TestService_RunAction_ErrorsDoNotContainSecrets(t *testing.T) {
	hosts := map[string]string{
		"unreachable":  "http://user:secret@127.0.0.1:1/secret?token=secret",
		"invalid port": "http://user:secret@127.0.0.1:bad/secret?token=secret",
		"no scheme":    "user:secret@127.0.0.1:1/secret",
	}

	for _, clientType := range []string{
		"ARIA2", "DELUGE_V1", "DELUGE_V2", "PORLA", "QBITTORRENT", "RTORRENT", "TRANSMISSION",
		"SABNZBD", "NZBGET",
		"LIDARR", "RADARR", "READARR", "SONARR", "SPORTARR", "WHISPARR",
	} {
		for name, host := range hosts {
			t.Run(clientType+" "+name, func(t *testing.T) {
				t.Parallel()

				client := &domain.Downloader{ID: 1, Name: "client", Type: domain.DownloaderType(clientType), Enabled: true, Host: host}
				service := &Service{
					log:            zerolog.Nop(),
					downloaderSvc:  downloader.NewService(zerolog.Nop(), redactDownloaderRepo{client: client}),
					rlsDownloadSvc: redactDownloadService{},
				}

				release := &domain.Release{TorrentName: "release", Protocol: domain.ReleaseProtocolTorrent}
				if clientType == "SABNZBD" || clientType == "NZBGET" {
					release.Protocol = domain.ReleaseProtocolNzb
				}

				_, err := service.RunAction(t.Context(), &domain.Action{Name: "action", Type: domain.ActionType(clientType), ClientID: 1}, release)
				if assert.Error(t, err) {
					assert.NotContains(t, err.Error(), "secret")
				}
			})
		}
	}
}

func TestService_RunAction_ErrorsDoNotContainMagnet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/torrents/add") {
			w.WriteHeader(http.StatusConflict)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "sid", Path: "/"})
		_, _ = w.Write([]byte("Ok."))
	}))
	defer srv.Close()

	client := &domain.Downloader{ID: 1, Name: "client", Type: domain.DownloaderTypeQbittorrent, Enabled: true, Host: srv.URL}
	service := &Service{
		log:            zerolog.Nop(),
		downloaderSvc:  downloader.NewService(zerolog.Nop(), redactDownloaderRepo{client: client}),
		rlsDownloadSvc: redactDownloadService{},
	}

	release := &domain.Release{
		TorrentName: "release",
		Protocol:    domain.ReleaseProtocolTorrent,
		MagnetURI:   "magnet:?xt=urn:btih:0123456789012345678901234567890123456789&dn=Some Name&tr=https%3A%2F%2Fexample.org%2Fsecret",
	}

	_, err := service.RunAction(t.Context(), &domain.Action{Name: "action", Type: domain.ActionTypeQbittorrent, ClientID: 1}, release)
	assert.ErrorContains(t, err, "magnet:")
	assert.NotContains(t, err.Error(), "secret")
}

func TestService_RunAction_WebhookErrorDoesNotContainSecrets(t *testing.T) {
	service := &Service{log: zerolog.Nop(), rlsDownloadSvc: redactDownloadService{}, httpClient: http.DefaultClient}

	_, err := service.RunAction(t.Context(), &domain.Action{Type: domain.ActionTypeWebhook, WebhookHost: "http://127.0.0.1:1/hook/secret?token=secret"}, &domain.Release{})
	assert.ErrorContains(t, err, "http://127.0.0.1:1")
	assert.NotContains(t, err.Error(), "secret")
}

func TestService_RunAction_DownloadErrorDoesNotContainSecrets(t *testing.T) {
	downloadURL := "https://example.org/download/secret/Some Name.torrent?passkey=secret"
	service := &Service{
		log:            zerolog.Nop(),
		rlsDownloadSvc: redactDownloadService{err: errors.New("unrecoverable error downloading file (%s) - status code: 401", downloadURL)},
	}

	_, err := service.RunAction(t.Context(), &domain.Action{Type: domain.ActionTypeWatchFolder}, &domain.Release{TorrentName: "release", DownloadURL: downloadURL})
	assert.ErrorContains(t, err, "file (https://example.org) - status code: 401")
	assert.NotContains(t, err.Error(), "secret")
}
