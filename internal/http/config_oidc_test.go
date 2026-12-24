// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/config"
	"github.com/autobrr/autobrr/internal/domain"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	oidcTestLogin = `"enabled":true,"issuer":"https://auth.example.com","client_id":"autobrr","redirect_url":"https://autobrr.example.com/api/auth/oidc/callback"`
	oidcTestFile  = `oidcEnabled = true
oidcIssuer = "https://auth.example.com"
oidcClientId = "autobrr"
oidcClientSecret = "s3cret"
oidcRedirectUrl = "https://autobrr.example.com/api/auth/oidc/callback"
`
)

type userCount int

func (c userCount) GetUserCount(context.Context) (int, error) { return int(c), nil }

func serveOIDCSettings(t *testing.T, file string, caller *Caller, users userCount) (*config.AppConfig, func(method, body string) *httptest.ResponseRecorder) {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(file), 0o600))
	cfg, err := config.Load(dir)
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Use(asCallerWithSlot(caller))
	r.Route("/config", newConfigHandler(newEncoder(zerolog.Nop()), buildInfo{}, cfg, oidcServiceStub{}, users).Routes)

	return cfg, func(method, body string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/config/oidc", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rr, req)
		return rr
	}
}

func asCallerWithSlot(caller *Caller) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, withCaller(withCallerSlot(r), caller))
		})
	}
}

func TestOIDCSettings_SaveAndGet(t *testing.T) {
	_, serve := serveOIDCSettings(t, "", testUser, 1)

	rr := serve(http.MethodPut, `{`+oidcTestLogin+`,"client_secret":"s3cret"}`)
	require.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())

	rr = serve(http.MethodGet, "")
	require.Equal(t, http.StatusOK, rr.Code)
	assert.NotContains(t, rr.Body.String(), "s3cret")

	var got oidcSettingsResponse
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&got))
	assert.Equal(t, "https://auth.example.com", got.Issuer)
	assert.True(t, got.ClientSecretSet)
	assert.True(t, got.RestartRequired)
}

func TestOIDCSettings_EmptySecretKeepsSaved(t *testing.T) {
	cfg, serve := serveOIDCSettings(t, oidcTestFile, testUser, 1)

	rr := serve(http.MethodPut, `{`+oidcTestLogin+`,"auto_redirect":true}`)
	require.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())

	saved, err := cfg.SavedOIDC()
	require.NoError(t, err)
	assert.Equal(t, "s3cret", saved.ClientSecret)
	assert.True(t, saved.AutoRedirect)
}

func TestOIDCSettings_KeepsSpacesInCredentials(t *testing.T) {
	cfg, serve := serveOIDCSettings(t, oidcTestFile, testUser, 1)

	rr := serve(http.MethodPut, `{`+oidcTestLogin+`,"client_secret":" s3 cret "}`)
	require.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())

	saved, err := cfg.SavedOIDC()
	require.NoError(t, err)
	assert.Equal(t, " s3 cret ", saved.ClientSecret)
}

func TestOIDCSettings_RequiresJSON(t *testing.T) {
	cfg, err := config.Load(t.TempDir())
	require.NoError(t, err)

	r := chi.NewRouter()
	r.Use(asCallerWithSlot(testUser))
	r.Route("/config", newConfigHandler(newEncoder(zerolog.Nop()), buildInfo{}, cfg, oidcServiceStub{}, userCount(1)).Routes)

	req := httptest.NewRequest(http.MethodPost, "/config/oidc/test", strings.NewReader(`{"issuer":"http://10.0.0.1"}`))
	req.Header.Set("Content-Type", "text/plain")
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnsupportedMediaType, rr.Code)
}

func TestOIDCSettings_RequiresUser(t *testing.T) {
	_, serve := serveOIDCSettings(t, oidcTestFile, &Caller{Method: domain.AuthMethodAPIKey, APIKey: &domain.APIKey{Scopes: []string{"config:read", "config:write"}}}, 1)

	assert.Equal(t, http.StatusForbidden, serve(http.MethodGet, "").Code)
	assert.Equal(t, http.StatusForbidden, serve(http.MethodPut, `{"enabled":false}`).Code)
}

func TestOIDCSettings_Rejects(t *testing.T) {
	oidcUser := &Caller{Method: domain.AuthMethodOIDC, Username: "admin", LoginAt: time.Now().Add(time.Hour).Unix()}
	oldOIDCUser := &Caller{Method: domain.AuthMethodOIDC, Username: "admin", LoginAt: time.Now().Add(-time.Hour).Unix()}

	for _, tt := range []struct {
		name   string
		file   string
		caller *Caller
		users  userCount
		body   string
		want   string
	}{
		{name: "missing secret", caller: testUser, body: `{` + oidcTestLogin + `}`, want: "client secret is required"},
		{name: "both allowed users", file: oidcTestFile, caller: testUser, body: `{` + oidcTestLogin + `,"allowed_subject":"a","allowed_email":"b"}`, want: "set only one of"},
		{name: "password user disables built-in login", file: oidcTestFile, caller: testUser, body: `{` + oidcTestLogin + `,"disable_built_in_login":true}`, want: "log in with OIDC again before"},
		{name: "oidc session from before the start disables built-in login", file: oidcTestFile, caller: oldOIDCUser, body: `{` + oidcTestLogin + `,"disable_built_in_login":true}`, want: "log in with OIDC again before"},
		{name: "disable oidc without a local user", file: oidcTestFile, caller: oidcUser, body: `{"enabled":false}`, want: "create-user first"},
		{name: "disable oidc with a local user", file: oidcTestFile, caller: oidcUser, users: 1, body: `{"enabled":false}`},
		{name: "oidc user disables built-in login", file: oidcTestFile, caller: oidcUser, body: `{` + oidcTestLogin + `,"disable_built_in_login":true}`},
		{name: "untested login without built-in login", file: oidcTestFile, caller: oidcUser, body: `{` + oidcTestLogin + `,"client_secret":"new","disable_built_in_login":true}`, want: "built-in login must stay enabled"},
		{name: "built-in login already disabled", file: oidcTestFile + "oidcDisableBuiltInLogin = true\n", caller: testUser, body: `{` + oidcTestLogin + `,"disable_built_in_login":true,"auto_redirect":true}`},
		{name: "forward authentication", file: "authTrustedUserHeader = \"Remote-User\"\n" + oidcTestFile, caller: testUser, body: `{` + oidcTestLogin + `}`, want: "cannot be used together with oidcEnabled"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, serve := serveOIDCSettings(t, tt.file, tt.caller, tt.users)
			before, err := cfg.SavedOIDC()
			require.NoError(t, err)

			rr := serve(http.MethodPut, tt.body)
			if tt.want == "" {
				assert.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())
				return
			}

			assert.Equal(t, http.StatusBadRequest, rr.Code)
			assert.Contains(t, rr.Body.String(), tt.want)

			after, err := cfg.SavedOIDC()
			require.NoError(t, err)
			assert.Equal(t, before, after)
		})
	}
}
