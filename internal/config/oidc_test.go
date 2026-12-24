// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testOIDC = domain.OIDCSettings{
	Enabled:      true,
	Issuer:       "https://auth.example.com",
	ClientID:     "autobrr",
	ClientSecret: `s3"cr\et = #1`,
	RedirectURL:  "https://autobrr.example.com/api/auth/oidc/callback",
	AutoRedirect: true,
	AllowedEmail: "me@example.com",
}

func loadConfigFile(t *testing.T, content string) (*AppConfig, string) {
	t.Helper()

	dir := t.TempDir()
	file := filepath.Join(dir, "config.toml")
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))

	cfg, err := Load(dir)
	require.NoError(t, err)

	return cfg, file
}

func TestSaveOIDC_DefaultConfig(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	require.NoError(t, err)

	require.NoError(t, cfg.SaveOIDC(testOIDC))

	assert.Equal(t, domain.OIDCSettings{}, cfg.Config.OIDCSettings(), "applies on restart only")

	saved, err := cfg.SavedOIDC()
	require.NoError(t, err)
	assert.Equal(t, testOIDC, saved)

	restarted, err := Load(dir)
	require.NoError(t, err)
	assert.Equal(t, testOIDC, restarted.Config.OIDCSettings())
}

func TestSaveOIDC_KeepsRestOfFile(t *testing.T) {
	cfg, file := loadConfigFile(t, `# my notes
port = 8080
#oidcIssuer = "https://example.com"
oidcIssuer = "https://old.example.com"
OIDCClientID = "autobrr"
logLevel = "DEBUG"
`)

	settings := cfg.Config.OIDCSettings()
	settings.Issuer = "https://new.example.com"
	require.NoError(t, cfg.SaveOIDC(settings))

	content, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, `# my notes
port = 8080
#oidcIssuer = "https://example.com"
oidcIssuer = "https://new.example.com"
OIDCClientID = "autobrr"
logLevel = "DEBUG"
`, string(content))
}

func TestSaveOIDC_RefusesLayoutItCannotEdit(t *testing.T) {
	content := "port = 8080\n[section]\nother = 1\n"
	cfg, file := loadConfigFile(t, content)

	assert.ErrorContains(t, cfg.SaveOIDC(testOIDC), "edit the file instead")

	got, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, content, string(got))
}

func TestSaveOIDC_EnvOverrides(t *testing.T) {
	secretFile := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secretFile, []byte("from-env\n"), 0o600))
	t.Setenv("AUTOBRR__OIDC_ISSUER", "https://env.example.com")
	t.Setenv("AUTOBRR__OIDC_CLIENT_SECRET_FILE", secretFile)

	cfg, file := loadConfigFile(t, `oidcIssuer = "https://file.example.com"`)
	assert.Equal(t, map[string]string{
		"issuer":        "AUTOBRR__OIDC_ISSUER",
		"client_secret": "AUTOBRR__OIDC_CLIENT_SECRET_FILE",
	}, cfg.OIDCEnvOverrides())

	require.NoError(t, cfg.SaveOIDC(testOIDC))

	saved, err := cfg.SavedOIDC()
	require.NoError(t, err)

	want := testOIDC
	want.Issuer = "https://env.example.com"
	want.ClientSecret = "from-env"
	assert.Equal(t, want, saved)

	content, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(content), `oidcIssuer = "https://file.example.com"`)
	assert.NotContains(t, string(content), "from-env")
	assert.NotContains(t, string(content), "oidcClientSecret")
}
