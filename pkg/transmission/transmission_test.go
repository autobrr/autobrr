// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package transmission

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/autobrr/autobrr/pkg/sharedhttp"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTLSServer(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"success","arguments":{}}`))
	}))
	t.Cleanup(server.Close)

	return server
}

func TestTLSSkipVerifyDoesNotAffectSharedTransport(t *testing.T) {
	server := newTLSServer(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	skipVerify := &http.Client{Transport: &customTransport{TLSSkipVerify: true}}
	res, err := skipVerify.Do(req)
	require.NoError(t, err)
	sharedhttp.DrainAndClose(res)

	shared := &http.Client{Transport: sharedhttp.Transport}
	res, err = shared.Do(req)
	if err == nil {
		sharedhttp.DrainAndClose(res)
	}
	assert.ErrorContains(t, err, "certificate")
}

func TestNewVerifiesTLSByDefault(t *testing.T) {
	server := newTLSServer(t)

	endpoint, err := url.Parse(server.URL)
	require.NoError(t, err)

	client, err := New(endpoint, &Config{})
	require.NoError(t, err)

	_, _, _, err = client.RPCVersion(t.Context())
	assert.ErrorContains(t, err, "certificate")
}
