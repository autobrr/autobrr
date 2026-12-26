// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sharedhttp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactError(t *testing.T) {
	parseErr := func(rawURL string) error {
		_, err := url.Parse(rawURL)
		require.Error(t, err)

		return errors.Wrap(err, "could not parse url: %s", rawURL)
	}

	_, noSchemeErr := http.Get("user:secret@127.0.0.1:1/secret")
	require.ErrorContains(t, noSchemeErr, "secret")

	magnet := "magnet:?xt=urn:btih:abc&dn=Some Name&tr=https%3A%2F%2Fexample.org%2Fsecret"

	tests := []struct {
		name      string
		err       error
		knownURLs []string
		want      string
	}{
		{name: "query", err: errors.New("get https://example.org/api?apikey=secret: refused"), want: "get https://example.org: refused"},
		{name: "path", err: errors.New(`Post "https://example.org:8080/download/secret/file.torrent": EOF`), want: `Post "https://example.org:8080": EOF`},
		{name: "userinfo", err: errors.New("could not connect to http://user:secret@example.org"), want: "could not connect to http://example.org"},
		{name: "two urls", err: errors.New("https://a.org/secret, https://b.org/secret"), want: "https://a.org, https://b.org"},
		{name: "slash in password", err: errors.New("get http://user:123/secret@example.org/: refused"), want: "get REDACTED: refused"},
		{name: "magnet", err: errors.New("could not add %s", "magnet:?xt=urn:btih:abc&tr=https%3A%2F%2Fexample.org%2Fsecret"), want: "could not add magnet:"},
		{name: "magnet with space", err: errors.New("could not add %s: conflict", magnet), knownURLs: []string{"", magnet}, want: "could not add magnet:: conflict"},
		{name: "no scheme", err: noSchemeErr, want: `Get "user:": unsupported protocol scheme "user"`},
		{name: "password read as port", err: parseErr("https://user:secret/x@example.org/"), want: "could not parse url: REDACTED: invalid url"},
		{name: "ip without scheme", err: parseErr("192.168.1.5:8080/secret"), want: "could not parse url: REDACTED: invalid url"},
		{name: "malformed dial address", err: &net.AddrError{Err: "too many colons in address", Addr: "user:secret@127.0.0.1:1"}, want: "address REDACTED: too many colons in address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RedactError(tt.err, tt.knownURLs...)
			assert.EqualError(t, got, tt.want)
			assert.ErrorIs(t, got, tt.err)
		})
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/secret/%zz")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()

	_, err := http.Get(srv.URL + "/secret")
	require.ErrorContains(t, err, "/secret/%zz")
	assert.EqualError(t, RedactError(err), `Get "`+srv.URL+`": invalid redirect location`)

	_, err = http.Get(`http://127.0.0.1:1/?x="&apikey=secret`)
	require.ErrorContains(t, err, "secret")
	assert.ErrorContains(t, RedactError(err), `Get "http://127.0.0.1:1": `)
	assert.NotContains(t, RedactError(err).Error(), "secret")

	other := errors.New("status code: 401")
	assert.Equal(t, other, RedactError(other))
	assert.NoError(t, RedactError(nil))
}
