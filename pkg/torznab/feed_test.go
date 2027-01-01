// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package torznab

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeedItem_parseAttributes(t *testing.T) {
	tests := []struct {
		name       string
		attributes Attributes
		want       string
	}{
		{
			name:       "bare id is prefixed with tt",
			attributes: Attributes{{Name: "imdb", Value: "0133093"}},
			want:       "tt0133093",
		},
		{
			name:       "prefixed id is kept as is",
			attributes: Attributes{{Name: "imdbid", Value: "tt0133093"}},
			want:       "tt0133093",
		},
		{
			name:       "empty value is ignored",
			attributes: Attributes{{Name: "imdb", Value: ""}},
			want:       "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &FeedItem{Attributes: tt.attributes}
			f.parseAttributes()

			assert.Equal(t, tt.want, f.ImdbId)
		})
	}
}

func TestFeedItem_parseAttributesMagnetURL(t *testing.T) {
	tests := []struct {
		name       string
		item       FeedItem
		attributes Attributes
		want       string
	}{
		{
			name:       "magneturl attr is picked up",
			attributes: Attributes{{Name: "magneturl", Value: "magnet:?xt=urn:btih:deadbeef"}},
			want:       "magnet:?xt=urn:btih:deadbeef",
		},
		{
			name:       "missing attr leaves it empty",
			attributes: Attributes{{Name: "seeders", Value: "10"}},
			want:       "",
		},
		{
			name:       "element takes precedence over attr",
			item:       FeedItem{MagnetURI: "magnet:?xt=urn:btih:fromelement"},
			attributes: Attributes{{Name: "magneturl", Value: "magnet:?xt=urn:btih:fromattr"}},
			want:       "magnet:?xt=urn:btih:fromelement",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.item
			f.Attributes = tt.attributes
			f.parseAttributes()

			assert.Equal(t, tt.want, f.MagnetURI)
		})
	}
}

func TestFeedItem_parseAttributesTvdb(t *testing.T) {
	tests := []struct {
		name       string
		attributes Attributes
		want       string
	}{
		{
			name:       "tvdbid attr",
			attributes: Attributes{{Name: "tvdbid", Value: "77537"}},
			want:       "77537",
		},
		{
			name:       "tvdb attr",
			attributes: Attributes{{Name: "tvdb", Value: "77537"}},
			want:       "77537",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &FeedItem{Attributes: tt.attributes}
			f.parseAttributes()

			assert.Equal(t, tt.want, f.TvdbId)
		})
	}
}

func TestTime_UnmarshalXML(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want time.Time
	}{
		{
			name: "numeric offset",
			raw:  "Tue, 29 Dec 2026 18:34:42 +0200",
			want: time.Date(2026, time.December, 29, 16, 34, 42, 0, time.UTC),
		},
		{
			name: "GMT",
			raw:  "Tue, 29 Dec 2026 16:34:42 GMT",
			want: time.Date(2026, time.December, 29, 16, 34, 42, 0, time.UTC),
		},
		{
			name: "UTC",
			raw:  "Tue, 29 Dec 2026 16:34:42 UTC",
			want: time.Date(2026, time.December, 29, 16, 34, 42, 0, time.UTC),
		},
		{
			name: "other named zone is unknown",
			raw:  "Tue, 29 Dec 2026 16:34:42 EST",
		},
		{
			name: "unsupported format is unknown",
			raw:  "2026-12-29 16:34:42",
		},
		{
			name: "empty is unknown",
			raw:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Time

			require.NoError(t, xml.Unmarshal([]byte("<pubDate>"+tt.raw+"</pubDate>"), &got))
			assert.True(t, tt.want.Equal(got.Time), "got %s, want %s", got.Time, tt.want)
		})
	}
}
