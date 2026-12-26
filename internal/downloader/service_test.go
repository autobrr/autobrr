// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package downloader

import (
	"context"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeDownloaderRepo struct {
	downloaderRepo
	client  domain.Downloader
	lookups int
}

func (r *fakeDownloaderRepo) FindByID(_ context.Context, _ int32) (*domain.Downloader, error) {
	r.lookups++
	client := r.client

	return &client, nil
}

func TestService_GetInstance_ClientReuse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		clientType domain.DownloaderType
		wantShared bool
	}{
		{name: "deluge_v1", clientType: domain.DownloaderTypeDelugeV1, wantShared: false},
		{name: "deluge_v2", clientType: domain.DownloaderTypeDelugeV2, wantShared: false},
		{name: "qbittorrent", clientType: domain.DownloaderTypeQbittorrent, wantShared: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := &fakeDownloaderRepo{client: domain.Downloader{ID: 1, Name: "client", Type: tt.clientType, Host: "localhost", Port: 58846}}
			s := NewService(zerolog.Nop(), repo)

			seen := make(map[any]struct{})
			for range 3 {
				instance, err := s.GetInstance(t.Context(), 1)
				require.NoError(t, err)
				require.NotNil(t, instance.client)

				seen[instance.client] = struct{}{}
			}

			if tt.wantShared {
				assert.Len(t, seen, 1)
			} else {
				assert.Len(t, seen, 3)
			}
			assert.Equal(t, 1, repo.lookups, "config should come from the cache after the first lookup")
		})
	}
}
