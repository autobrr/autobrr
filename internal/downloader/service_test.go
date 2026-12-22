// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package downloader

import (
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

func TestService_InvalidHostErrorsDoNotContainSecrets(t *testing.T) {
	for _, clientType := range []domain.DownloaderType{
		domain.DownloaderTypeAria2,
		domain.DownloaderTypeQbittorrent,
		domain.DownloaderTypeTransmission,
	} {
		t.Run(string(clientType), func(t *testing.T) {
			_, err := NewService(zerolog.Nop(), nil).initInstance(&domain.Downloader{
				Name: "client name",
				Type: clientType,
				Host: "http://user:secret@localhost:bad/secret",
			})
			assert.ErrorContains(t, err, "client name")
			assert.NotContains(t, err.Error(), "secret")
		})
	}
}
