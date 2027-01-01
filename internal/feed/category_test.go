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

func TestSource_categoryFilters(t *testing.T) {
	const caps = `<caps><categories>
<category id="2000" name="Movies"><subcat id="2050" name="BluRay"/><subcat id="2060" name="3D"/></category>
</categories></caps>`

	const response = `<rss version="2.0"><channel><title>Mock Indexer</title><item>
<title>Some.Movie.2026.1080p.BluRay.x264-GROUP</title>
<guid>https://mock.local/details/1</guid>
<pubDate>Mon, 05 Oct 2026 10:00:00 +0000</pubDate>
<category>2050</category>
<attr name="category" value="2050"/>
</item></channel></rss>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")

		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(caps))
			return
		}

		_, _ = w.Write([]byte(response))
	}))
	defer srv.Close()

	tests := []struct {
		name      string
		filter    domain.Filter
		wantMatch bool
	}{
		{name: "match parent name", filter: domain.Filter{MatchCategories: "Movies"}, wantMatch: true},
		{name: "match parent id", filter: domain.Filter{MatchCategories: "2000"}, wantMatch: true},
		{name: "match subcategory name", filter: domain.Filter{MatchCategories: "Movies/BluRay"}, wantMatch: true},
		{name: "match subcategory id", filter: domain.Filter{MatchCategories: "2050"}, wantMatch: true},
		{name: "match another subcategory", filter: domain.Filter{MatchCategories: "Movies/3D,2060"}},
		{name: "except subcategory", filter: domain.Filter{ExceptCategories: "Movies/BluRay"}},
		{name: "except another subcategory", filter: domain.Filter{ExceptCategories: "Movies/3D"}, wantMatch: true},
	}

	for _, feedType := range []domain.FeedType{domain.FeedTypeNewznab, domain.FeedTypeTorznab} {
		t.Run(string(feedType), func(t *testing.T) {
			f := &domain.Feed{Type: string(feedType), URL: srv.URL, Indexer: domain.IndexerMinimal{Name: "Mock Feed", Identifier: "mock-feed"}}

			src, err := (&Service{}).newSource(t.Context(), f, zerolog.Nop())
			require.NoError(t, err)

			res, err := src.fetch(t.Context(), 0)
			require.NoError(t, err)
			require.Len(t, res.entries, 1)

			rls := res.entries[0].release()
			assert.Equal(t, "Movies", rls.Category, "category")
			assert.Equal(t, []string{"Movies", "2000", "Movies/BluRay", "2050"}, rls.Categories, "categories")

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					_, matched := tt.filter.CheckFilter(rls)
					assert.Equal(t, tt.wantMatch, matched)
				})
			}
		})
	}
}
