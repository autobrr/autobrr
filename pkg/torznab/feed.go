// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package torznab

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/autobrr/autobrr/pkg/errors"
)

type Feed struct {
	Channel Channel `xml:"channel"`
	Raw     string
}

func (f Feed) Len() int {
	return len(f.Channel.Items)
}

type Channel struct {
	Title string      `xml:"title"`
	Items []*FeedItem `xml:"item"`
	// Paging matches newznab:response, torznab:response and un-namespaced response elements.
	Paging Paging `xml:"response"`
}

// Paging is the response element carrying the offset and total item count of the query.
type Paging struct {
	Offset int `xml:"offset,attr"`
	Total  int `xml:"total,attr"`
}

type SearchResponse struct {
	Title string      `xml:"title"`
	Items []*FeedItem `xml:"item"`
	Raw   string
	// Limit is the page size requested from the indexer.
	Limit int
	// Total is the item count the indexer reports for the query, zero when unreported.
	Total int
}

type Response struct {
	Channel struct {
		Items []*FeedItem `xml:"item"`
	} `xml:"channel"`
}

type ProwlarrIndexer struct {
	Text string `xml:",chardata"`
	ID   string `xml:"id,attr"`
}

type JackettIndexer struct {
	Text string `xml:",chardata"`
	ID   string `xml:"id,attr"`
}

type Attributes []ItemAttr

type Enclosure struct {
	URL    string `xml:"url,attr"`
	Length string `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

type FeedItem struct {
	Title           string           `xml:"title,omitempty"`
	GUID            string           `xml:"guid,omitempty"`
	PubDate         Time             `xml:"pubDate,omitempty"`
	ProwlarrIndexer *ProwlarrIndexer `xml:"prowlarrindexer,omitempty"`
	JackettIndexer  *JackettIndexer  `xml:"jackettindexer,omitempty"`
	Comments        string           `xml:"comments"`
	Size            uint64           `xml:"size"`
	Link            string           `xml:"link"`
	MagnetURI       string           `xml:"magneturl,omitempty"`
	Enclosures      []Enclosure      `xml:"enclosure,omitempty"`
	Category        []int            `xml:"category,omitempty"`
	Categories      Categories
	Files           int
	Genres          []string `xml:"genre,omitempty"`

	// Attributes
	TvdbId string `xml:"tvdb,omitempty"`
	ImdbId string `xml:"imdb,omitempty"`
	TmdbId string `xml:"tmdb,omitempty"`

	Grabs    int `xml:"-"`
	Seeders  int `xml:"-"`
	Leechers int `xml:"leechers"`
	Peers    int `xml:"-"`

	MinimumRatio    float64 `xml:"-"`
	MinimumSeedTime int     `xml:"-"`

	// DownloadVolumeFactor is the share of the download that counts towards the user's ratio.
	// It is 1 when the indexer does not report it, unless the item is tagged as freeleech.
	DownloadVolumeFactor float64 `xml:"-"`
	UploadVolumeFactor   float64 `xml:"-"`

	Author    string `xml:"-"`
	Freeleech bool   `xml:"-"`
	Internal  bool   `xml:"-"`
	// TODO parse extra flags

	Attributes Attributes `xml:"attr"`
}

func (f *FeedItem) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	// Create a type alias to avoid infinite recursion
	type Alias FeedItem

	// Create an auxiliary struct that embeds the alias
	aux := &struct {
		*Alias
		// some indexers put a name here instead of an id
		Category []string `xml:"category"`
	}{
		Alias: (*Alias)(f),
	}

	// Decode into the auxiliary struct
	if err := d.DecodeElement(aux, &start); err != nil {
		return err
	}

	for _, category := range aux.Category {
		f.addCategory(category)
	}

	f.parseAttributes()

	return nil
}

// addCategory adds a category id to Category, ignoring names and ids it already has.
func (f *FeedItem) addCategory(value string) {
	id, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || slices.Contains(f.Category, id) {
		return
	}

	f.Category = append(f.Category, id)
}

// TorrentEnclosure returns the item's last torrent enclosure, or nil when it has none.
func (f *FeedItem) TorrentEnclosure() *Enclosure {
	for i, e := range slices.Backward(f.Enclosures) {
		if e.Type == "application/x-bittorrent" {
			return &f.Enclosures[i]
		}
	}

	return nil
}

type ItemAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

// MapCategories fills Categories from the item's category ids, using the indexer's caps categories.
func (f *FeedItem) MapCategories(categories []Category) {
	for _, id := range f.Category {
		f.Categories = f.Categories.appendUnique(resolveCategory(id, categories)...)
	}
}

func (f *FeedItem) parseAttributes() {
	// the factors are optional, and a missing one means normal traffic, not free
	f.DownloadVolumeFactor = 1
	f.UploadVolumeFactor = 1

	hasDownloadVolumeFactor := false

	for _, attr := range f.Attributes {
		switch attr.Name {
		case "category":
			f.addCategory(attr.Value)
		case "author":
			f.Author = attr.Value
			break
		case "grabs":
			if parsedInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.Grabs = int(parsedInt)
				break
			}
		case "seeders":
			if parsedInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.Seeders = int(parsedInt)
				break
			}
		case "leechers":
			if parsedInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.Leechers = int(parsedInt)
				break
			}
		case "peers":
			if parsedInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.Peers = int(parsedInt)
				break
			}
		case "files":
			if parsedInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.Files = int(parsedInt)
				break
			}
		case "minimumratio":
			if parseFloat, err := strconv.ParseFloat(attr.Value, 32); err == nil {
				f.MinimumRatio = parseFloat
				break
			}
		case "minimumseedtime":
			if parseInt, err := strconv.ParseInt(attr.Value, 0, 32); err == nil {
				f.MinimumSeedTime = int(parseInt)
				break
			}
		case "tag":
			if attr.Value == "internal" {
				f.Internal = true
			}
			if attr.Value == "freeleech" {
				f.Freeleech = true
			}
			break
		case "downloadvolumefactor":
			if parsedFloat, err := strconv.ParseFloat(attr.Value, 32); err == nil {
				f.DownloadVolumeFactor = parsedFloat
				hasDownloadVolumeFactor = true
				break
			}
		case "uploadvolumefactor":
			if parsedFloat, err := strconv.ParseFloat(attr.Value, 32); err == nil {
				f.UploadVolumeFactor = parsedFloat
				break
			}
		case "imdb", "imdbid":
			if f.ImdbId == "" && attr.Value != "" {
				if !strings.HasPrefix(attr.Value, "tt") {
					f.ImdbId = "tt" + attr.Value
				} else {
					f.ImdbId = attr.Value
				}
				break
			}
		case "tvdb", "tvdbid":
			if f.TvdbId == "" {
				f.TvdbId = attr.Value
				break
			}
		case "tmdb", "tmdbid":
			if f.TmdbId == "" {
				f.TmdbId = attr.Value
				break
			}
		case "genre":
			f.Genres = strings.Split(attr.Value, ",")
		case "magneturl":
			if f.MagnetURI == "" {
				f.MagnetURI = attr.Value
			}
		}
	}

	if f.Freeleech && !hasDownloadVolumeFactor {
		f.DownloadVolumeFactor = 0
	}

	if f.Leechers == 0 && f.Peers > 0 && f.Seeders > 0 {
		f.Leechers = f.Peers - f.Seeders
	}
}

// dateLayouts are the RSS date formats. GMT and UTC are literals instead of time.RFC1123, which
// accepts any zone name and gives the ones it does not know, like EST, a zero offset.
var dateLayouts = []string{
	time.RFC1123Z,
	"Mon, 02 Jan 2006 15:04:05 GMT",
	"Mon, 02 Jan 2006 15:04:05 UTC",
}

// Time credits: https://github.com/mrobinsn/go-newznab/blob/cd89d9c56447859fa1298dc9a0053c92c45ac7ef/newznab/structs.go#L150
type Time struct {
	time.Time
}

func (t *Time) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if err := e.EncodeToken(start); err != nil {
		return errors.Wrap(err, "failed to encode xml token")
	}
	if err := e.EncodeToken(xml.CharData([]byte(t.UTC().Format(time.RFC1123Z)))); err != nil {
		return errors.Wrap(err, "failed to encode xml token")
	}
	if err := e.EncodeToken(xml.EndElement{Name: start.Name}); err != nil {
		return errors.Wrap(err, "failed to encode xml token")
	}
	return nil
}

func (t *Time) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw string

	if err := d.DecodeElement(&raw, &start); err != nil {
		return errors.Wrap(err, "could not decode element")
	}

	for _, layout := range dateLayouts {
		if date, err := time.Parse(layout, raw); err == nil {
			t.Time = date
			return nil
		}
	}

	// one bad date must not fail the whole feed, a zero time means unknown
	t.Time = time.Time{}

	return nil
}
