// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package torznab

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeedItem_MapCategories(t *testing.T) {
	t.Parallel()

	bareCaps := []Category{
		{ID: 2000, Name: "Movies", SubCategories: []Category{{ID: 2040, Name: "HD"}, {ID: 2050, Name: "3D"}, {ID: 2060, Name: "BluRay"}}},
		{ID: 3000, Name: "Music", SubCategories: []Category{{ID: 3010, Name: "MP3"}}},
		{ID: 5040, Name: "TV HD"},
		{ID: 10000, Name: "Anime", SubCategories: []Category{{ID: 10010, Name: "Dub"}}},
		{ID: 100001, Name: "Movie Packs"},
	}
	fullCaps := []Category{
		{ID: 2000, Name: "Movies", SubCategories: []Category{{ID: 2040, Name: "Movies/HD"}, {ID: 2090, Name: "movies/x265"}}},
		{ID: 4000, Name: "PC", SubCategories: []Category{{ID: 4030, Name: "Mac/PowerPC"}}},
	}

	tests := []struct {
		name string
		ids  []int
		caps []Category
		want Categories
	}{
		{
			name: "uhd without caps",
			ids:  []int{2045},
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2045, Name: "Movies/UHD"}},
		},
		{
			name: "bluray and 3d without caps",
			ids:  []int{2050, 2060},
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2050, Name: "Movies/BluRay"}, {ID: 2060, Name: "Movies/3D"}},
		},
		{
			name: "parent without caps",
			ids:  []int{5000},
			want: Categories{{ID: 5000, Name: "TV"}},
		},
		{
			name: "other range without caps",
			ids:  []int{8010},
			want: Categories{{ID: 8000, Name: "Other"}, {ID: 8010, Name: "Other/Misc"}},
		},
		{
			name: "old other range without caps",
			ids:  []int{10},
			want: Categories{{ID: 0, Name: "Other"}, {ID: 10, Name: "Other/Misc"}},
		},
		{
			name: "old spec id without caps",
			ids:  []int{5999},
			want: Categories{{ID: 5000, Name: "TV"}, {ID: 5999, Name: "TV/Other"}},
		},
		{
			name: "unknown standard id keeps the parent",
			ids:  []int{2999},
			want: Categories{{ID: 2000, Name: "Movies"}},
		},
		{
			name: "unknown custom id is skipped",
			ids:  []int{100002},
			caps: bareCaps,
		},
		{
			name: "caps win over the built-in names",
			ids:  []int{2050, 2060},
			caps: bareCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2050, Name: "Movies/3D"}, {ID: 2060, Name: "Movies/BluRay"}},
		},
		{
			name: "standard id missing from the caps",
			ids:  []int{2045},
			caps: bareCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2045, Name: "Movies/UHD"}},
		},
		{
			name: "full subcategory name is not prefixed again",
			ids:  []int{2040},
			caps: fullCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2040, Name: "Movies/HD"}},
		},
		{
			name: "full subcategory name in another case",
			ids:  []int{2090},
			caps: fullCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2090, Name: "movies/x265"}},
		},
		{
			name: "bare subcategory name with a slash",
			ids:  []int{4030},
			caps: fullCaps,
			want: Categories{{ID: 4000, Name: "PC"}, {ID: 4030, Name: "PC/Mac/PowerPC"}},
		},
		{
			name: "renamed parent keeps the built-in name",
			ids:  []int{3010},
			caps: bareCaps,
			want: Categories{{ID: 3000, Name: "Audio"}, {ID: 3000, Name: "Music"}, {ID: 3010, Name: "Music/MP3"}},
		},
		{
			name: "standard subcategory at the top level of the caps",
			ids:  []int{5040},
			caps: bareCaps,
			want: Categories{{ID: 5000, Name: "TV"}, {ID: 5040, Name: "TV HD"}},
		},
		{
			name: "parent and subcategory listed by the item",
			ids:  []int{2040, 2000, 2040},
			caps: bareCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2040, Name: "Movies/HD"}},
		},
		{
			name: "custom id 10000",
			ids:  []int{10000},
			caps: bareCaps,
			want: Categories{{ID: 10000, Name: "Anime"}},
		},
		{
			name: "custom subcategory",
			ids:  []int{10010},
			caps: bareCaps,
			want: Categories{{ID: 10000, Name: "Anime"}, {ID: 10010, Name: "Anime/Dub"}},
		},
		{
			name: "standard and custom",
			ids:  []int{2040, 100001},
			caps: bareCaps,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2040, Name: "Movies/HD"}, {ID: 100001, Name: "Movie Packs"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := &FeedItem{Category: tt.ids}

			item.MapCategories(tt.caps)

			assert.Equal(t, tt.want, item.Categories)
		})
	}
}

func TestCategories_MainName(t *testing.T) {
	t.Parallel()

	movies := Category{ID: 2000, Name: "Movies"}
	moviesHD := Category{ID: 2040, Name: "Movies/HD"}
	tv := Category{ID: 5000, Name: "TV"}
	custom := Category{ID: 100001, Name: "Movie Packs"}

	tests := []struct {
		name       string
		categories Categories
		want       string
	}{
		{name: "no categories"},
		{name: "parent", categories: Categories{movies}, want: "Movies"},
		{name: "parent and subcategory", categories: Categories{movies, moviesHD}, want: "Movies"},
		{name: "renamed parent", categories: Categories{{ID: 3000, Name: "Audio"}, {ID: 3000, Name: "Music"}, {ID: 3010, Name: "Music/MP3"}}, want: "Audio"},
		{name: "different parents", categories: Categories{movies, moviesHD, tv}},
		{name: "standard and custom", categories: Categories{movies, moviesHD, custom}, want: "Movies"},
		{name: "custom before standard", categories: Categories{custom, movies, moviesHD}, want: "Movies"},
		{name: "single custom", categories: Categories{custom}, want: "Movie Packs"},
		{name: "subcategory before parent", categories: Categories{moviesHD, movies}, want: "Movies"},
		{name: "subcategories without parent", categories: Categories{moviesHD, {ID: 2050, Name: "Movies/BluRay"}}, want: "Movies"},
		{name: "custom subcategory of a standard one first", categories: Categories{{ID: 5040, Name: "TV HD"}, {ID: 10010, Name: "TV HD/Packs"}, tv}, want: "TV"},
		{name: "custom parent and subcategory", categories: Categories{{ID: 10000, Name: "Anime"}, {ID: 10010, Name: "Anime/Dub"}}, want: "Anime"},
		{name: "custom subcategory before parent", categories: Categories{{ID: 10010, Name: "Anime/Dub"}, {ID: 10000, Name: "Anime"}}, want: "Anime"},
		{name: "custom subcategories of different parents", categories: Categories{{ID: 10000, Name: "Anime"}, {ID: 10010, Name: "Anime/Dub"}, {ID: 11000, Name: "Packs"}, {ID: 11010, Name: "Packs/Old"}}},
		{name: "several custom", categories: Categories{custom, {ID: 100002, Name: "Packs"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.categories.MainName())
		})
	}
}

func TestFeedItem_UnmarshalXML_categories(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload string
		want    Categories
	}{
		{
			name: "text category uses the attributes",
			payload: `<category>Anime</category>
<newznab:attr name="category" value="5070"/><newznab:attr name="category" value="5040"/>
<torznab:attr name="category" value="5070"/><torznab:attr name="category" value="5040"/>`,
			want: Categories{{ID: 5000, Name: "TV"}, {ID: 5070, Name: "TV/Anime"}, {ID: 5040, Name: "TV/HD"}},
		},
		{
			name:    "text next to a numeric category",
			payload: `<category>Anime</category><category>5070</category>`,
			want:    Categories{{ID: 5000, Name: "TV"}, {ID: 5070, Name: "TV/Anime"}},
		},
		{
			name: "numeric categories repeated in the attributes",
			payload: `<category>2000</category><category>2040</category>
<torznab:attr name="category" value="2000"/><torznab:attr name="category" value="2040"/>`,
			want: Categories{{ID: 2000, Name: "Movies"}, {ID: 2040, Name: "Movies/HD"}},
		},
		{
			name:    "numeric category without attributes",
			payload: `<category> 2040 </category>`,
			want:    Categories{{ID: 2000, Name: "Movies"}, {ID: 2040, Name: "Movies/HD"}},
		},
		{
			name:    "only text",
			payload: `<category>Anime</category><torznab:attr name="category" value="Anime"/>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var item FeedItem
			require.NoError(t, xml.Unmarshal([]byte(`<item>`+tt.payload+`</item>`), &item))
			item.MapCategories(nil)

			assert.Equal(t, tt.want, item.Categories)
		})
	}
}
