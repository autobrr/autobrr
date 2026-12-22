// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sharedhttp

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "query", url: "https://example.org/api?apikey=secret", want: "https://example.org"},
		{name: "path", url: "https://example.org:8080/download/1/secret/file.torrent", want: "https://example.org:8080"},
		{name: "userinfo", url: "https://user:secret@example.org/", want: "https://example.org"},
		{name: "magnet", url: "magnet:?xt=urn:btih:abc&tr=https%3A%2F%2Fexample.org%2Fsecret", want: "magnet:"},
		{name: "invalid", url: "https://example.org/secret\x7f", want: "REDACTED"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, RedactURL(tt.url))
		})
	}
}

func TestRedactError(t *testing.T) {
	_, err := http.Get("http://127.0.0.1:1/path-secret?apikey=query-secret")
	require.Error(t, err)

	redacted := RedactError(err)
	assert.Contains(t, redacted.Error(), `Get "http://127.0.0.1:1": `)
	assert.NotContains(t, redacted.Error(), "secret")

	// callers decide on retries by these types
	var urlErr *url.Error
	assert.ErrorAs(t, redacted, &urlErr)
	var opErr *net.OpError
	assert.ErrorAs(t, redacted, &opErr)

	_, err = url.Parse("https://user:secret/x@example.org/")
	require.Error(t, err)
	assert.EqualError(t, RedactError(err), `parse "REDACTED": invalid port`)

	_, err = url.Parse("192.168.1.5:8080/secret")
	require.Error(t, err)
	assert.EqualError(t, RedactError(err), `parse "REDACTED": first path segment in URL cannot contain colon`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://example.org/secret/%zz")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()

	_, err = http.Get(srv.URL + "/secret")
	require.ErrorContains(t, err, "secret/%zz")
	assert.EqualError(t, RedactError(err), `Get "`+srv.URL+`": invalid redirect location`)

	other := errors.New("other")
	assert.Equal(t, other, RedactError(other))
	assert.NoError(t, RedactError(nil))
}
