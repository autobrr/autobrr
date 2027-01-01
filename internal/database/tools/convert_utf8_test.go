// Copyright (c) 2021-2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_toValidUTF8(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want string
	}{
		{name: "ascii", s: "That.Show.S01E01.1080p.WEB-DL-GRP", want: "That.Show.S01E01.1080p.WEB-DL-GRP"},
		{name: "valid_utf8", s: "Les Misérables 明日", want: "Les Misérables 明日"},
		{name: "latin1", s: "Joker: Folie \xe0 Deux", want: "Joker: Folie à Deux"},
		{name: "latin1_multiple", s: "Lamb AKA D\xfdri\xf0 2021", want: "Lamb AKA Dýrið 2021"},
		{name: "latin1_trailing", s: "Drag Race Espa\xf1a", want: "Drag Race España"},
		{name: "cp1252_punctuation", s: "It\x92s \x93quoted\x94 \x96 80\x80", want: "It’s “quoted” – 80€"},
		{name: "mixed_valid_and_invalid", s: "Dr\xf8mmebyggerne é", want: "Drømmebyggerne é"},
		{name: "truncated_utf8_sequence", s: "abc\xe2\x82", want: "abcâ‚"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, toValidUTF8(tt.s))
		})
	}
}
