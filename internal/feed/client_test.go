// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package feed

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRSSParser_ErrorsDoNotContainSecrets(t *testing.T) {
	parser := NewFeedParser(http.DefaultClient, "", "")

	_, err := parser.ParseURLWithContext(t.Context(), "http://127.0.0.1:1/rss/secret?passkey=secret")
	assert.ErrorContains(t, err, "127.0.0.1:1")
	assert.NotContains(t, err.Error(), "secret")
}
