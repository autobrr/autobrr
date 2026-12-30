// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package newznab

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Category struct {
	ID            int        `xml:"id,attr"`
	Name          string     `xml:"name,attr"`
	SubCategories []Category `xml:"subcat"`
}

func (c Category) String() string {
	return fmt.Sprintf("%s[%d]", c.Name, c.ID)
}

var newzCategory = regexp.MustCompile(`(?m)(.+)\[(.+)\]`)

func (c Category) FromString(str string) {
	match := newzCategory.FindAllString(str, -1)

	c.Name = match[1]
	c.ID, _ = strconv.Atoi(match[2])
}

const (
	CustomCategoryOffset = 100000

	// customCategoryStart is the first id outside the standard categories
	customCategoryStart = 10000
)

// Standard categories, in the layout shared by Jackett and Prowlarr. They are only
// the fallback for what an indexer leaves out of its caps.
// https://github.com/Jackett/Jackett/blob/master/src/Jackett.Common/Models/TorznabCatType.cs
// https://github.com/Prowlarr/Prowlarr/blob/develop/src/NzbDrone.Core/Indexers/NewznabStandardCategory.cs
var (
	CategoryConsole            = Category{1000, "Console", nil}
	CategoryConsole_NDS        = Category{1010, "Console/NDS", nil}
	CategoryConsole_PSP        = Category{1020, "Console/PSP", nil}
	CategoryConsole_Wii        = Category{1030, "Console/Wii", nil}
	CategoryConsole_XBOX       = Category{1040, "Console/XBox", nil}
	CategoryConsole_XBOX360    = Category{1050, "Console/XBox 360", nil}
	CategoryConsole_Wiiware    = Category{1060, "Console/Wiiware", nil}
	CategoryConsole_XBOX360DLC = Category{1070, "Console/XBox 360 DLC", nil}
	CategoryConsole_PS3        = Category{1080, "Console/PS3", nil}
	CategoryConsole_Other      = Category{1090, "Console/Other", nil}
	CategoryConsole_3DS        = Category{1110, "Console/3DS", nil}
	CategoryConsole_PSVita     = Category{1120, "Console/PS Vita", nil}
	CategoryConsole_WiiU       = Category{1130, "Console/WiiU", nil}
	CategoryConsole_XBOXOne    = Category{1140, "Console/XBox One", nil}
	CategoryConsole_PS4        = Category{1180, "Console/PS4", nil}
	CategoryMovies             = Category{2000, "Movies", nil}
	CategoryMovies_Foreign     = Category{2010, "Movies/Foreign", nil}
	CategoryMovies_Other       = Category{2020, "Movies/Other", nil}
	CategoryMovies_SD          = Category{2030, "Movies/SD", nil}
	CategoryMovies_HD          = Category{2040, "Movies/HD", nil}
	CategoryMovies_UHD         = Category{2045, "Movies/UHD", nil}
	CategoryMovies_BluRay      = Category{2050, "Movies/BluRay", nil}
	CategoryMovies_3D          = Category{2060, "Movies/3D", nil}
	CategoryMovies_DVD         = Category{2070, "Movies/DVD", nil}
	CategoryMovies_WEBDL       = Category{2080, "Movies/WEB-DL", nil}
	CategoryMovies_x265        = Category{2090, "Movies/x265", nil}
	CategoryAudio              = Category{3000, "Audio", nil}
	CategoryAudio_MP3          = Category{3010, "Audio/MP3", nil}
	CategoryAudio_Video        = Category{3020, "Audio/Video", nil}
	CategoryAudio_Audiobook    = Category{3030, "Audio/Audiobook", nil}
	CategoryAudio_Lossless     = Category{3040, "Audio/Lossless", nil}
	CategoryAudio_Other        = Category{3050, "Audio/Other", nil}
	CategoryAudio_Foreign      = Category{3060, "Audio/Foreign", nil}
	CategoryPC                 = Category{4000, "PC", nil}
	CategoryPC_0day            = Category{4010, "PC/0day", nil}
	CategoryPC_ISO             = Category{4020, "PC/ISO", nil}
	CategoryPC_Mac             = Category{4030, "PC/Mac", nil}
	CategoryPC_MobileOther     = Category{4040, "PC/Mobile-Other", nil}
	CategoryPC_Games           = Category{4050, "PC/Games", nil}
	CategoryPC_MobileIOS       = Category{4060, "PC/Mobile-iOS", nil}
	CategoryPC_MobileAndroid   = Category{4070, "PC/Mobile-Android", nil}
	CategoryTV                 = Category{5000, "TV", nil}
	CategoryTV_WEBDL           = Category{5010, "TV/WEB-DL", nil}
	CategoryTV_FOREIGN         = Category{5020, "TV/Foreign", nil}
	CategoryTV_SD              = Category{5030, "TV/SD", nil}
	CategoryTV_HD              = Category{5040, "TV/HD", nil}
	CategoryTV_UHD             = Category{5045, "TV/UHD", nil}
	CategoryTV_Other           = Category{5050, "TV/Other", nil}
	CategoryTV_Sport           = Category{5060, "TV/Sport", nil}
	CategoryTV_Anime           = Category{5070, "TV/Anime", nil}
	CategoryTV_Documentary     = Category{5080, "TV/Documentary", nil}
	CategoryTV_x265            = Category{5090, "TV/x265", nil}
	CategoryXXX                = Category{6000, "XXX", nil}
	CategoryXXX_DVD            = Category{6010, "XXX/DVD", nil}
	CategoryXXX_WMV            = Category{6020, "XXX/WMV", nil}
	CategoryXXX_XviD           = Category{6030, "XXX/XviD", nil}
	CategoryXXX_x264           = Category{6040, "XXX/x264", nil}
	CategoryXXX_UHD            = Category{6045, "XXX/UHD", nil}
	CategoryXXX_Pack           = Category{6050, "XXX/Pack", nil}
	CategoryXXX_Imageset       = Category{6060, "XXX/ImageSet", nil}
	CategoryXXX_Other          = Category{6070, "XXX/Other", nil}
	CategoryXXX_SD             = Category{6080, "XXX/SD", nil}
	CategoryXXX_WEBDL          = Category{6090, "XXX/WEB-DL", nil}
	CategoryBooks              = Category{7000, "Books", nil}
	CategoryBooks_Mags         = Category{7010, "Books/Mags", nil}
	CategoryBooks_Ebook        = Category{7020, "Books/EBook", nil}
	CategoryBooks_Comics       = Category{7030, "Books/Comics", nil}
	CategoryBooks_Technical    = Category{7040, "Books/Technical", nil}
	CategoryBooks_Other        = Category{7050, "Books/Other", nil}
	CategoryBooks_Foreign      = Category{7060, "Books/Foreign", nil}
	CategoryOther              = Category{8000, "Other", nil}
	CategoryOther_Misc         = Category{8010, "Other/Misc", nil}
	CategoryOther_Hashed       = Category{8020, "Other/Hashed", nil}

	// IDs from the older nZEDb spec that do not clash with the layout above
	// https://github.com/nZEDb/nZEDb/blob/0.x/docs/newznab_api_specification.txt#L627
	CategoryZedOther         = Category{0, "Other", nil}
	CategoryZedOther_Misc    = Category{10, "Other/Misc", nil}
	CategoryZedOther_Hashed  = Category{20, "Other/Hashed", nil}
	CategoryZedConsole_Other = Category{1999, "Console/Other", nil}
	CategoryZedAudio_Other   = Category{3999, "Audio/Other", nil}
	CategoryZedTV_Other      = Category{5999, "TV/Other", nil}
	CategoryZedXXX_Other     = Category{6999, "XXX/Other", nil}
	CategoryZedBooks_Other   = Category{7999, "Books/Other", nil}
)

var AllCategories = Categories{
	CategoryConsole,
	CategoryConsole_NDS,
	CategoryConsole_PSP,
	CategoryConsole_Wii,
	CategoryConsole_XBOX,
	CategoryConsole_XBOX360,
	CategoryConsole_Wiiware,
	CategoryConsole_XBOX360DLC,
	CategoryConsole_PS3,
	CategoryConsole_Other,
	CategoryConsole_3DS,
	CategoryConsole_PSVita,
	CategoryConsole_WiiU,
	CategoryConsole_XBOXOne,
	CategoryConsole_PS4,
	CategoryMovies,
	CategoryMovies_Foreign,
	CategoryMovies_Other,
	CategoryMovies_SD,
	CategoryMovies_HD,
	CategoryMovies_UHD,
	CategoryMovies_BluRay,
	CategoryMovies_3D,
	CategoryMovies_DVD,
	CategoryMovies_WEBDL,
	CategoryMovies_x265,
	CategoryAudio,
	CategoryAudio_MP3,
	CategoryAudio_Video,
	CategoryAudio_Audiobook,
	CategoryAudio_Lossless,
	CategoryAudio_Other,
	CategoryAudio_Foreign,
	CategoryPC,
	CategoryPC_0day,
	CategoryPC_ISO,
	CategoryPC_Mac,
	CategoryPC_MobileOther,
	CategoryPC_Games,
	CategoryPC_MobileIOS,
	CategoryPC_MobileAndroid,
	CategoryTV,
	CategoryTV_WEBDL,
	CategoryTV_FOREIGN,
	CategoryTV_SD,
	CategoryTV_HD,
	CategoryTV_UHD,
	CategoryTV_Other,
	CategoryTV_Sport,
	CategoryTV_Anime,
	CategoryTV_Documentary,
	CategoryTV_x265,
	CategoryXXX,
	CategoryXXX_DVD,
	CategoryXXX_WMV,
	CategoryXXX_XviD,
	CategoryXXX_x264,
	CategoryXXX_UHD,
	CategoryXXX_Pack,
	CategoryXXX_Imageset,
	CategoryXXX_Other,
	CategoryXXX_SD,
	CategoryXXX_WEBDL,
	CategoryBooks,
	CategoryBooks_Mags,
	CategoryBooks_Ebook,
	CategoryBooks_Comics,
	CategoryBooks_Technical,
	CategoryBooks_Other,
	CategoryBooks_Foreign,
	CategoryOther,
	CategoryOther_Misc,
	CategoryOther_Hashed,
	CategoryZedOther,
	CategoryZedOther_Misc,
	CategoryZedOther_Hashed,
	CategoryZedConsole_Other,
	CategoryZedAudio_Other,
	CategoryZedTV_Other,
	CategoryZedXXX_Other,
	CategoryZedBooks_Other,
}

// ParentCategory returns the built-in top level category for c, or c itself when it is indexer specific.
func ParentCategory(c Category) Category {
	switch {
	case c.ID < 1000:
		return CategoryZedOther
	case c.ID < 2000:
		return CategoryConsole
	case c.ID < 3000:
		return CategoryMovies
	case c.ID < 4000:
		return CategoryAudio
	case c.ID < 5000:
		return CategoryPC
	case c.ID < 6000:
		return CategoryTV
	case c.ID < 7000:
		return CategoryXXX
	case c.ID < 8000:
		return CategoryBooks
	case c.ID < customCategoryStart:
		return CategoryOther
	}

	return c
}

// resolveCategory returns the category with the given id, preceded by its parents.
// The indexer's caps decide what an id means, since indexers disagree on some of the
// standard ones, such as 2050 and 2060.
func resolveCategory(id int, caps []Category) Categories {
	var categories Categories

	// filters match on the built-in parent name, which the caps may spell differently
	if id < customCategoryStart {
		categories = append(categories, ParentCategory(Category{ID: id}))
	}

	for _, parent := range caps {
		if parent.ID == id {
			return append(categories, Category{ID: parent.ID, Name: parent.Name})
		}

		for _, sub := range parent.SubCategories {
			if sub.ID == id {
				return append(categories,
					Category{ID: parent.ID, Name: parent.Name},
					Category{ID: sub.ID, Name: subCategoryName(parent.Name, sub.Name)},
				)
			}
		}
	}

	for _, category := range AllCategories {
		if category.ID == id {
			return append(categories, category)
		}
	}

	return categories
}

// subCategoryName prefixes name with its parent. Most indexers send the bare "HD",
// while Jackett and Prowlarr send the full "Movies/HD".
func subCategoryName(parent, name string) string {
	if isSubCategoryName(parent, name) {
		return name
	}

	return parent + "/" + name
}

func isSubCategoryName(parent, name string) bool {
	prefix := parent + "/"

	return len(name) > len(prefix) && strings.EqualFold(name[:len(prefix)], prefix)
}

type Categories []Category

// appendUnique appends the categories that are not already in the list.
func (slice Categories) appendUnique(categories ...Category) Categories {
	for _, category := range categories {
		exists := slices.ContainsFunc(slice, func(c Category) bool {
			return c.ID == category.ID && strings.EqualFold(c.Name, category.Name)
		})
		if !exists {
			slice = append(slice, category)
		}
	}

	return slice
}

// MainName returns the name of the parent the standard categories share, or nothing when they
// span several. Jackett and Prowlarr send the tracker's own category next to the standard ones,
// so indexer specific categories only count when there is nothing else.
func (slice Categories) MainName() string {
	if len(slice) == 1 {
		return slice[0].Name
	}

	var main *Category
	for _, category := range slice {
		if category.ID >= customCategoryStart {
			continue
		}

		parent := ParentCategory(category)
		if main == nil {
			main = &parent
			continue
		}

		if parent.ID != main.ID {
			return ""
		}
	}

	if main == nil {
		return slice.customParentName()
	}

	return main.Name
}

// customParentName returns the name of the category all the others are subcategories of.
func (slice Categories) customParentName() string {
	for _, parent := range slice {
		isParent := !slices.ContainsFunc(slice, func(c Category) bool {
			return c.ID != parent.ID && !isSubCategoryName(parent.Name, c.Name)
		})
		if isParent {
			return parent.Name
		}
	}

	return ""
}

func (slice Categories) Subset(ids ...int) Categories {
	cats := Categories{}

	for _, cat := range AllCategories {
		for _, id := range ids {
			if cat.ID == id {
				cats = append(cats, cat)
			}
		}
	}

	return cats
}

func (slice Categories) Len() int {
	return len(slice)
}

func (slice Categories) Less(i, j int) bool {
	return slice[i].ID < slice[j].ID
}

func (slice Categories) Swap(i, j int) {
	slice[i], slice[j] = slice[j], slice[i]
}
