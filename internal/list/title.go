// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package list

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	// replaceRegexp replaces Unicode punctuation, symbols, separators, C1 controls, and soft hyphens with wildcards.
	replaceRegexp      = regexp.MustCompile(`[\p{P}\p{S}\p{Z}\x{0080}-\x{009F}\x{00AD}]`)
	questionmarkRegexp = regexp.MustCompile(`[?]{2,}`)
	// parentheticalRegexp strips parenthesized tokens such as (2024) or (US).
	parentheticalRegexp  = regexp.MustCompile(`\(\S+\)`)
	parenthesesEndRegexp = regexp.MustCompile(`\)$`)

	// Release names write a superscript either joined to or separated from the preceding word (Alien3, Alien.3).
	joinedNumberReplacer = strings.NewReplacer("¹", "1", "²", "2", "³", "3", "¼", " 1 4 ", "½", " 1 2 ", "¾", " 3 4 ")
	spacedNumberReplacer = strings.NewReplacer("¹", " 1 ", "²", " 2 ", "³", " 3 ", "¼", " 1 4 ", "½", " 1 2 ", "¾", " 3 4 ")

	apostropheReplacer = strings.NewReplacer("'", "", "´", "", "`", "", "‘", "", "’", "")
)

// foldLatin returns s with Latin diacritics stripped and non-decomposing Latin letters folded to ASCII.
// Non-Latin scripts (such as Japanese kana with dakuten) are left untouched.
func foldLatin(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}

	normalized := s
	if !norm.NFC.IsNormalString(s) {
		normalized = norm.NFC.String(s)
	}
	var b strings.Builder
	b.Grow(len(normalized))

	prevLatin := false
	for _, r := range normalized {
		if unicode.Is(unicode.Mn, r) {
			if !prevLatin {
				b.WriteRune(r)
			}
			continue
		}

		// Unicode classifies the micro sign as Common rather than Latin, but release names write it as "u".
		prevLatin = unicode.Is(unicode.Latin, r) || r == 'µ'
		if r < 0x80 || !prevLatin {
			b.WriteRune(r)
			continue
		}

		for _, dr := range norm.NFD.String(string(r)) {
			if unicode.Is(unicode.Mn, dr) {
				continue
			}

			switch dr {
			case 'Ø':
				b.WriteByte('O')
			case 'ø':
				b.WriteByte('o')
			case 'Ł':
				b.WriteByte('L')
			case 'ł':
				b.WriteByte('l')
			case 'Đ', 'Ð':
				b.WriteByte('D')
			case 'đ', 'ð':
				b.WriteByte('d')
			case 'ß':
				b.WriteString("ss")
			case 'ẞ':
				b.WriteString("SS")
			case 'Æ':
				b.WriteString("AE")
			case 'æ':
				b.WriteString("ae")
			case 'Œ':
				b.WriteString("OE")
			case 'œ':
				b.WriteString("oe")
			case 'Þ':
				b.WriteString("TH")
			case 'þ':
				b.WriteString("th")
			case 'ı':
				b.WriteByte('i')
			case 'ª':
				b.WriteByte('a')
			case 'º':
				b.WriteByte('o')
			case 'Ħ':
				b.WriteByte('H')
			case 'ħ':
				b.WriteByte('h')
			case 'Ŧ':
				b.WriteByte('T')
			case 'ŧ':
				b.WriteByte('t')
			case 'Ŋ':
				b.WriteByte('N')
			case 'ŋ':
				b.WriteByte('n')
			case 'ŉ':
				b.WriteString("'n")
			case 'Ĳ':
				b.WriteString("IJ")
			case 'ĳ':
				b.WriteString("ij")
			case 'Ŀ':
				b.WriteByte('L')
			case 'ŀ':
				b.WriteByte('l')
			case 'ĸ':
				b.WriteByte('q')
			case 'ſ':
				b.WriteByte('s')
			case 'µ':
				b.WriteByte('u')
			default:
				b.WriteRune(dr)
			}
		}
	}

	return b.String()
}

// generateVariations returns variations of the title with optionally removing apostrophes and info in parentheses.
func generateVariations(title string, removeApostrophes, removeParenthetical bool) []string {
	var variation string

	if removeParenthetical {
		variation = parentheticalRegexp.ReplaceAllString(title, "")
		variation = strings.TrimRight(variation, " ")
	} else {
		variation = parenthesesEndRegexp.ReplaceAllString(title, "?")
	}

	if removeApostrophes {
		variation = apostropheReplacer.Replace(variation)
	}
	variation = replaceRegexp.ReplaceAllString(variation, "?")
	variation = questionmarkRegexp.ReplaceAllString(variation, "*")

	return []string{
		variation,
		strings.TrimRight(variation, "?* "),
	}
}

func titleVariations(title string) []string {
	if replaceRegexp.ReplaceAllString(title, "") == "" {
		return []string{title}
	}

	variants := []string{title}
	if composed := norm.NFC.String(title); composed != title {
		variants = append(variants, composed)
	}
	if folded := foldLatin(title); folded != title {
		variants = append(variants, folded)
	}
	for _, v := range slices.Clone(variants) {
		for _, replacer := range []*strings.Replacer{joinedNumberReplacer, spacedNumberReplacer} {
			if expanded := replacer.Replace(v); expanded != v {
				variants = append(variants, strings.Join(strings.Fields(expanded), " "))
			}
		}
	}

	var result []string
	for _, v := range variants {
		result = slices.Concat(
			result,
			generateVariations(v, false, false),
			generateVariations(v, true, false),
			generateVariations(v, false, true),
			generateVariations(v, true, true),
		)
	}

	return result
}

// titleFragments returns wildcard-wrapped variations of title for building a larger pattern.
// Short fragments are kept, so the combined pattern must go through Titles.Add to be checked for being overbroad.
// Symbol-only titles return nothing, as they would vanish from the combined pattern and leave it matching too much.
func titleFragments(title string) []string {
	if strings.TrimSpace(replaceRegexp.ReplaceAllString(title, "")) == "" {
		return nil
	}

	fragments := map[string]struct{}{}
	for _, titleVar := range titleVariations(title) {
		if titleVar = strings.Trim(titleVar, "?* "); titleVar != "" {
			fragments["*"+titleVar+"*"] = struct{}{}
		}
	}

	return slices.Collect(maps.Keys(fragments))
}

func processTitle(title string, matchRelease bool) []string {
	if strings.TrimSpace(title) == "" {
		return nil
	}

	t := NewTitleSet()
	for _, titleVar := range titleVariations(title) {
		t.Add(titleVar, matchRelease)
	}

	return t.Titles()
}

type Titles struct {
	tm map[string]struct{}

	matchReleases bool
}

func NewTitleSet() *Titles {
	return &Titles{
		tm: map[string]struct{}{},
	}
}

func (ts *Titles) Len() int {
	return len(ts.tm)
}

func isOverbroadWildcard(title string) bool {
	if !strings.ContainsRune(title, '*') {
		return false
	}

	literals := 0
	for _, r := range title {
		if r != '*' && r != '?' && r != ' ' {
			literals++
			if literals >= 2 {
				return false
			}
		}
	}

	return true
}

func (ts *Titles) Add(title string, wrapNow bool) {
	pattern := title
	if wrapNow || ts.matchReleases {
		title = strings.Trim(strings.ReplaceAll(title, ",", "?"), "?* ")
		pattern = "*" + title + "*"
	}

	if strings.Trim(title, "?* ") == "" || isOverbroadWildcard(pattern) {
		return
	}

	if wrapNow {
		title = pattern
	}

	ts.tm[title] = struct{}{}
}

// AddTitle adds normalized matching variations of title to the set.
func (ts *Titles) AddTitle(title string) bool {
	if strings.TrimSpace(title) == "" {
		return false
	}

	for _, titleVar := range titleVariations(title) {
		ts.Add(titleVar, false)
	}

	return true
}

func (ts *Titles) FilterString() string {
	keys := slices.Sorted(maps.Keys(ts.tm))
	if len(keys) == 0 {
		return ""
	}

	if ts.matchReleases {
		for i, key := range keys {
			keys[i] = "*" + key + "*"
		}

		return strings.Join(keys, ",")
	}

	return strings.Join(keys, ",")
}

func (ts *Titles) Titles() []string {
	return slices.Collect(maps.Keys(ts.tm))
}
