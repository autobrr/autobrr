// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package feed

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	combinedGUID       = "https://mock.local/view/1"
	combinedNZBURL     = "https://mock.local/nzbs/1.nzb"
	combinedTorrentURL = "https://mock.local/torrents/1.torrent"

	nzbEnclosure     = `<enclosure url="` + combinedNZBURL + `" type="application/x-nzb" length="0"/>`
	torrentEnclosure = `<enclosure url="` + combinedTorrentURL + `" type="application/x-bittorrent" length="1000"/>`
)

// newCombinedSource serves a single item holding whatever body points to at request time.
func newCombinedSource(t *testing.T, feedType domain.FeedType, body *string) source {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")

		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps/>`))
			return
		}

		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Mock Indexer</title><item>
<title>Some.Show.S01E01.1080p.WEB-DL.H.264-GROUP</title>
<guid>` + combinedGUID + `</guid>
<link>` + combinedGUID + `</link>
<pubDate>Mon, 05 Oct 2026 10:00:00 +0000</pubDate>` + *body + `
</item></channel></rss>`))
	}))
	t.Cleanup(srv.Close)

	src, err := (&Service{}).newSource(t.Context(), &domain.Feed{Type: string(feedType), URL: srv.URL}, zerolog.Nop())
	require.NoError(t, err)

	return src
}

func TestSource_combinedEnclosures(t *testing.T) {
	tests := []struct {
		name     string
		feedType domain.FeedType
		body     string
		want     string
	}{
		{name: "newznab with nzb last", feedType: domain.FeedTypeNewznab, body: torrentEnclosure + nzbEnclosure, want: combinedNZBURL},
		{name: "newznab with nzb first", feedType: domain.FeedTypeNewznab, body: nzbEnclosure + torrentEnclosure, want: combinedNZBURL},
		{name: "torznab with nzb last", feedType: domain.FeedTypeTorznab, body: torrentEnclosure + nzbEnclosure, want: combinedTorrentURL},
		{name: "torznab with nzb first", feedType: domain.FeedTypeTorznab, body: nzbEnclosure + torrentEnclosure, want: combinedTorrentURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := newCombinedSource(t, tt.feedType, &tt.body).fetch(t.Context(), 0)
			require.NoError(t, err)
			require.Len(t, res.entries, 1)

			assert.Equal(t, tt.want, res.entries[0].release().DownloadURL)
		})
	}
}

func TestRefreshJob_fetchNew_enclosures(t *testing.T) {
	tests := []struct {
		name     string
		feedType domain.FeedType
		body     string
		wantNew  bool
	}{
		{name: "newznab torrent only is skipped", feedType: domain.FeedTypeNewznab, body: torrentEnclosure},
		{name: "newznab without enclosure is kept", feedType: domain.FeedTypeNewznab, wantNew: true},
		{name: "newznab unexpected type is kept", feedType: domain.FeedTypeNewznab, body: `<enclosure url="https://mock.local/1" type="application/octet-stream"/>`, wantNew: true},
		{name: "newznab torrent next to an unexpected type is kept", feedType: domain.FeedTypeNewznab, body: torrentEnclosure + `<enclosure url="https://mock.local/1" type="application/octet-stream"/>`, wantNew: true},
		{name: "torznab torrent only is kept", feedType: domain.FeedTypeTorznab, body: torrentEnclosure, wantNew: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := newStatefulCacheRepo()
			j := &refreshJob{
				log:       zerolog.Nop(),
				feed:      &domain.Feed{ID: 4},
				src:       newCombinedSource(t, tt.feedType, &tt.body),
				repo:      &recordingFeedRepo{},
				cacheRepo: cache,
			}

			got, err := j.fetchNew(t.Context())
			require.NoError(t, err)

			if !tt.wantNew {
				assert.Empty(t, got)
				assert.Empty(t, cache.existing)
				return
			}

			assert.Len(t, got, 1)
			assert.True(t, cache.existing[combinedGUID])
		})
	}
}

func TestRefreshJob_fetchNew_nzbAddedLater(t *testing.T) {
	body := torrentEnclosure
	cache := newStatefulCacheRepo()
	j := &refreshJob{
		log:       zerolog.Nop(),
		feed:      &domain.Feed{ID: 4},
		src:       newCombinedSource(t, domain.FeedTypeNewznab, &body),
		repo:      &recordingFeedRepo{},
		cacheRepo: cache,
	}

	got, err := j.fetchNew(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Empty(t, cache.existing)

	body = torrentEnclosure + nzbEnclosure

	got, err = j.fetchNew(t.Context())
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, combinedNZBURL, got[0].release().DownloadURL)

	got, err = j.fetchNew(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got, "the item is only new once")
}
