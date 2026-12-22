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
		{name: "slash in password", url: "http://user:123/secret@example.org/", want: "REDACTED"},
		{name: "slash in password with email as user", url: "http://user@example.org:123/secret@example.org/", want: "REDACTED"},
		{name: "already redacted", url: "REDACTED", want: "REDACTED"},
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

	_, err = url.Parse("https://user@[secret]/")
	require.Error(t, err)
	assert.EqualError(t, RedactError(err), `parse "REDACTED": invalid host`)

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

func TestRedactMessage(t *testing.T) {
	_, noSchemeErr := http.Get("user:secret@127.0.0.1:1/secret")
	require.ErrorContains(t, noSchemeErr, "secret")

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "url in text", err: errors.New("get http://user:secret@example.org:1/secret?key=secret: refused"), want: "get http://example.org:1: refused"},
		{name: "quoted url", err: errors.New(`Post "https://example.org/secret": EOF`), want: `Post "https://example.org": EOF`},
		{name: "magnet", err: errors.New("could not add magnet:?xt=urn:btih:abc&tr=https%3A%2F%2Fexample.org%2Fsecret"), want: "could not add magnet:"},
		{name: "two urls", err: errors.New("https://a.org/secret, https://b.org/secret"), want: "https://a.org, https://b.org"},
		{name: "no scheme", err: noSchemeErr, want: `Get "user:": unsupported protocol scheme "user"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RedactMessage(tt.err)
			assert.EqualError(t, got, tt.want)
			assert.ErrorIs(t, got, tt.err)
		})
	}

	magnet := "magnet:?xt=urn:btih:abc&dn=Some Name&tr=https%3A%2F%2Fexample.org%2Fsecret"
	assert.EqualError(t, RedactMessage(errors.New("could not add "+magnet+": conflict"), "", magnet), "could not add magnet:: conflict")

	other := errors.New("status code: 401")
	assert.Equal(t, other, RedactMessage(other))
	assert.NoError(t, RedactMessage(nil))
}
