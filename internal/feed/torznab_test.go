package feed

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/torznab"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTorznabSource_toRelease(t *testing.T) {
	const (
		magnetURI  = "magnet:?xt=urn:btih:deadbeef"
		proxyURL   = "http://jackett:9117/dl/mock/?jackett_apikey=key&file=Some.Release"
		torrentURL = "https://fake-feed.com/download/00000.torrent"
	)

	torrentEnclosure := []torznab.Enclosure{{URL: torrentURL, Type: "application/x-bittorrent"}}
	magnetEnclosure := []torznab.Enclosure{{URL: magnetURI, Type: "application/x-bittorrent"}}

	tests := []struct {
		name            string
		settings        *domain.FeedSettingsJSON
		item            torznab.FeedItem
		wantDownloadURL string
		wantMagnetURI   string
	}{
		{
			name:            "no feed settings keeps the torrent url",
			item:            torznab.FeedItem{Link: torrentURL, Enclosures: torrentEnclosure},
			wantDownloadURL: torrentURL,
		},
		{
			name:            "torrent type ignores the magneturl attr",
			settings:        &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeTorrent},
			item:            torznab.FeedItem{Link: torrentURL, Enclosures: torrentEnclosure, MagnetURI: magnetURI},
			wantDownloadURL: torrentURL,
		},
		{
			name:          "magnet in the link",
			settings:      &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeMagnet},
			item:          torznab.FeedItem{Link: magnetURI},
			wantMagnetURI: magnetURI,
		},
		{
			name:          "magnet in the enclosure",
			settings:      &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeMagnet},
			item:          torznab.FeedItem{Link: proxyURL, Enclosures: magnetEnclosure},
			wantMagnetURI: magnetURI,
		},
		{
			name:            "magneturl attr wins over the proxy link",
			settings:        &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeMagnet},
			item:            torznab.FeedItem{Link: proxyURL, MagnetURI: magnetURI},
			wantDownloadURL: proxyURL,
			wantMagnetURI:   magnetURI,
		},
		{
			name:            "proxy link is kept for ResolveMagnetURI to follow",
			settings:        &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeMagnet},
			item:            torznab.FeedItem{Link: proxyURL},
			wantDownloadURL: proxyURL,
			wantMagnetURI:   proxyURL,
		},
		{
			name:          "magnet never stays in the download url",
			settings:      &domain.FeedSettingsJSON{DownloadType: domain.FeedDownloadTypeTorrent},
			item:          torznab.FeedItem{Link: proxyURL, Enclosures: magnetEnclosure},
			wantMagnetURI: magnetURI,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := &torznabSource{
				log: zerolog.Nop(),
				feed: &domain.Feed{
					Indexer:  domain.IndexerMinimal{Name: "Mock Feed", Identifier: "mock-feed"},
					Settings: tt.settings,
				},
			}

			tt.item.Title = "Some.Release.Title.2022.09.22.720p.WEB.h264-GROUP"

			rls := src.toRelease(&tt.item)

			assert.Equal(t, tt.wantDownloadURL, rls.DownloadURL, "download url")
			assert.Equal(t, tt.wantMagnetURI, rls.MagnetURI, "magnet uri")
		})
	}
}

func TestTorznabSource_fetch(t *testing.T) {
	offsets := make(chan string, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != "caps" {
			select {
			case offsets <- r.URL.Query().Get("offset"):
			default:
			}
		}

		fixture := "testdata/torznab/torznab_response.xml"
		if r.URL.Query().Get("t") == "caps" {
			fixture = "testdata/torznab/caps_response.xml"
		}

		payload, err := os.ReadFile(fixture)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	f := &domain.Feed{
		Type:    string(domain.FeedTypeTorznab),
		URL:     srv.URL,
		Indexer: domain.IndexerMinimal{Name: "Mock Feed", Identifier: "mock-feed"},
	}

	src, err := (&Service{}).newSource(t.Context(), f, zerolog.Nop())
	require.NoError(t, err)

	res, err := src.fetch(t.Context(), 50)
	require.NoError(t, err)

	assert.Equal(t, "50", <-offsets, "offset sent to the indexer")
	assert.NotEmpty(t, res.raw)
	require.NotEmpty(t, res.entries)

	for _, e := range res.entries {
		assert.NotEmpty(t, e.key)

		rls := e.release()
		assert.Equal(t, e.title, rls.TorrentName)
		assert.Equal(t, domain.ReleaseImplementationTorznab, rls.Implementation)
	}
}

func TestTorznabSource_toRelease_metadata(t *testing.T) {
	pubDate := time.Date(2026, time.September, 24, 5, 58, 24, 0, time.UTC)

	s := &torznabSource{
		log:  zerolog.Nop(),
		feed: &domain.Feed{Indexer: domain.IndexerMinimal{Name: "Mock Feed", Identifier: "mock-feed"}},
	}

	rls := s.toRelease(&torznab.FeedItem{
		Title:   "That Show S01 2160p ATVP WEB-DL DDP 5.1 Atmos DV HEVC-NOGROUP",
		TvdbId:  "12345",
		ImdbId:  "tt1234567",
		TmdbId:  "54321",
		PubDate: torznab.Time{Time: pubDate},
	})

	assert.Equal(t, 12345, rls.MetaTVDB, "tvdb id")
	assert.Equal(t, "tt1234567", rls.MetaIMDB, "imdb id")
	assert.Equal(t, 54321, rls.MetaTMDB, "tmdb id")
	assert.Equal(t, pubDate, rls.PublishDate, "publish date")
}

func TestTorznabSource_toRelease_freeleech(t *testing.T) {
	tests := []struct {
		name          string
		attrs         string
		wantFreeleech bool
		wantPercent   int
		wantBonus     []string
	}{
		{name: "factor missing"},
		{name: "factor empty", attrs: `<attr name="downloadvolumefactor" value=""/>`},
		{name: "factor 1", attrs: `<attr name="downloadvolumefactor" value="1"/>`},
		{name: "factor 0.5", attrs: `<attr name="downloadvolumefactor" value="0.5"/>`, wantPercent: 50, wantBonus: []string{"Freeleech50"}},
		{name: "factor 0", attrs: `<attr name="downloadvolumefactor" value="0"/>`, wantFreeleech: true, wantPercent: 100, wantBonus: []string{"Freeleech", "Freeleech100"}},
		{name: "factor missing with freeleech tag", attrs: `<attr name="tag" value="freeleech"/>`, wantFreeleech: true, wantPercent: 100, wantBonus: []string{"Freeleech", "Freeleech100"}},
		{name: "factor wins over freeleech tag", attrs: `<attr name="tag" value="freeleech"/><attr name="downloadvolumefactor" value="1"/>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var item torznab.FeedItem
			require.NoError(t, xml.Unmarshal([]byte(`<item><title>Some.Release.2026.1080p</title>`+tt.attrs+`</item>`), &item))

			s := &torznabSource{feed: &domain.Feed{}}
			rls := s.toRelease(&item)

			assert.Equal(t, tt.wantFreeleech, rls.Freeleech)
			assert.Equal(t, tt.wantPercent, rls.FreeleechPercent)
			assert.ElementsMatch(t, tt.wantBonus, rls.Bonus)

			_, matched := (&domain.Filter{Freeleech: true}).CheckFilter(rls)
			assert.Equal(t, tt.wantFreeleech, matched)
		})
	}
}

func TestNativeTorznabSignedEnclosure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/openApi/torznab/api", r.URL.Path)
		assert.Equal(t, "sample_key", r.URL.Query().Get("apikey"))
		assert.False(t, r.URL.Query().Has("cat"), "omit empty category filters")
		w.Header().Set("Content-Type", "application/xml")
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><server title="Example"/><limits default="50" max="100"/><searching><search available="yes" supportedParams="q"/></searching><categories><category id="2000" name="Movies"/></categories></caps>`))
			return
		}
		_, _ = w.Write([]byte(`<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><title>Example</title>
   <item><title>Example.2026.1080p</title><guid isPermaLink="false">opaque-id</guid><comments>https://example.org/#/torrent/detail/42</comments>
   <link>https://example.org/download?token=a%2Bb</link><size>123456</size><pubDate>Tue, 15 Dec 2026 00:00:00 +0800</pubDate>
   <enclosure type="application/x-bittorrent" length="123456" url="https://example.org/download?token=a%2Bb"/>
   <torznab:attr name="size" value="123456"/><torznab:attr name="downloadvolumefactor" value="0"/><torznab:attr name="seeders" value="6"/></item></channel></rss>`))
	}))
	defer srv.Close()
	src, err := (&Service{}).newSource(t.Context(), &domain.Feed{Type: string(domain.FeedTypeTorznab), URL: srv.URL + "/openApi/torznab/api", ApiKey: "sample_key"}, zerolog.Nop())
	require.NoError(t, err)
	res, err := src.fetch(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, res.entries, 1)
	assert.Equal(t, "opaque-id", res.entries[0].key)
	release := res.entries[0].release()
	assert.True(t, release.Freeleech)
	assert.Equal(t, "https://example.org/download?token=a%2Bb", release.DownloadURL)
	assert.Equal(t, "https://example.org/#/torrent/detail/42", release.InfoURL)
}
