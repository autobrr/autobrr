// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package config

import (
	"bytes"
	"os"
	"path"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/spf13/viper"
)

// oidcField ties an OIDC setting to its names in the API, config.toml and the
// environment. Exactly one of flag and text is set.
type oidcField struct {
	name string
	key  string
	env  string
	flag *bool
	text *string
}

func oidcFields(s *domain.OIDCSettings) []oidcField {
	return []oidcField{
		{name: "enabled", key: "oidcEnabled", env: "OIDC_ENABLED", flag: &s.Enabled},
		{name: "issuer", key: "oidcIssuer", env: "OIDC_ISSUER", text: &s.Issuer},
		{name: "client_id", key: "oidcClientId", env: "OIDC_CLIENT_ID", text: &s.ClientID},
		{name: "client_secret", key: "oidcClientSecret", env: "OIDC_CLIENT_SECRET", text: &s.ClientSecret},
		{name: "redirect_url", key: "oidcRedirectUrl", env: "OIDC_REDIRECT_URL", text: &s.RedirectURL},
		{name: "disable_built_in_login", key: "oidcDisableBuiltInLogin", env: "OIDC_DISABLE_BUILT_IN_LOGIN", flag: &s.DisableBuiltInLogin},
		{name: "auto_redirect", key: "oidcAutoRedirect", env: "OIDC_AUTO_REDIRECT", flag: &s.AutoRedirect},
		{name: "allowed_subject", key: "oidcAllowedSubject", env: "OIDC_ALLOWED_SUBJECT", text: &s.AllowedSubject},
		{name: "allowed_email", key: "oidcAllowedEmail", env: "OIDC_ALLOWED_EMAIL", text: &s.AllowedEmail},
	}
}

func (f oidcField) value() any {
	if f.flag != nil {
		return *f.flag
	}

	return *f.text
}

func (f oidcField) tomlValue() string {
	if f.flag != nil {
		return strconv.FormatBool(*f.flag)
	}

	return tomlString(*f.text)
}

func (f oidcField) copyFrom(src oidcField) {
	if f.flag != nil {
		*f.flag = *src.flag
		return
	}

	*f.text = *src.text
}

// oidcEnvOverrides maps the API name of each OIDC setting that the environment
// provides to the variable it comes from.
func oidcEnvOverrides() map[string]string {
	overrides := make(map[string]string)

	for _, f := range oidcFields(&domain.OIDCSettings{}) {
		if GetEnvStr(f.env) == "" {
			continue
		}

		name := EnvVarPrefix + f.env
		if os.Getenv(name+"_FILE") != "" {
			name += "_FILE"
		}

		overrides[f.name] = name
	}

	return overrides
}

// OIDCEnvOverrides returns the OIDC settings that environment variables override,
// keyed by API name, with the variable each one comes from.
func (c *AppConfig) OIDCEnvOverrides() map[string]string {
	return c.oidcEnv
}

// SavedOIDC returns the OIDC settings the next start will use: those in the
// config file, with environment variables taking precedence.
func (c *AppConfig) SavedOIDC() (domain.OIDCSettings, error) {
	c.m.Lock()
	defer c.m.Unlock()

	content, err := os.ReadFile(c.filePath())
	if err != nil {
		return domain.OIDCSettings{}, errors.Wrap(err, "could not read config file: %s", c.filePath())
	}

	_, saved, err := parseOIDC(content)
	if err != nil {
		return domain.OIDCSettings{}, err
	}

	return c.WithOIDCEnv(saved), nil
}

// WithOIDCEnv returns settings with the values provided by the environment, which
// cannot change while autobrr runs, restored from the running config.
func (c *AppConfig) WithOIDCEnv(settings domain.OIDCSettings) domain.OIDCSettings {
	running := c.Config.OIDCSettings()
	from := oidcFields(&running)

	for i, f := range oidcFields(&settings) {
		if _, ok := c.oidcEnv[f.name]; ok {
			f.copyFrom(from[i])
		}
	}

	return settings
}

// UpdateOIDC passes the saved OIDC settings to update and writes the ones it
// returns to the config file, unless it returns an error. The file is locked
// throughout, so update must not call back into c for the saved settings.
//
// The running config is left alone, because the login routes and provider are only
// set up at startup. Settings provided by the environment are not written, which
// also keeps a secret passed that way out of the file.
func (c *AppConfig) UpdateOIDC(update func(saved domain.OIDCSettings) (domain.OIDCSettings, error)) error {
	c.m.Lock()
	defer c.m.Unlock()

	filePath := c.filePath()

	content, err := os.ReadFile(filePath)
	if err != nil {
		return errors.Wrap(err, "could not read config file: %s", filePath)
	}

	want, saved, err := parseOIDC(content)
	if err != nil {
		return err
	}

	settings, err := update(c.WithOIDCEnv(saved))
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	old := oidcFields(&saved)

	for i, f := range oidcFields(&settings) {
		if _, ok := c.oidcEnv[f.name]; ok || f.value() == old[i].value() {
			continue
		}

		want[strings.ToLower(f.key)] = f.value()
		lines = setTomlLine(lines, f.key, f.tomlValue())
	}

	output := []byte(strings.Join(lines, "\n"))

	// The edit is line based, so in a layout it does not understand, such as a
	// multi-line string, it could change other settings too.
	if got, _, err := parseOIDC(output); err != nil || !reflect.DeepEqual(got, want) {
		return errors.New("could not update the OIDC settings in %s, edit the file instead", filePath)
	}

	if err := replaceFile(filePath, output); err != nil {
		return errors.Wrap(err, "could not write config file: %s", filePath)
	}

	return nil
}

func (c *AppConfig) filePath() string {
	return path.Join(c.Config.ConfigPath, "config.toml")
}

// parseOIDC returns every setting in content, keyed in lower case, and the OIDC
// ones. It uses its own viper instance, since the global one also feeds the config
// watcher.
func parseOIDC(content []byte) (map[string]any, domain.OIDCSettings, error) {
	v := viper.New()
	v.SetConfigType("toml")

	if err := v.ReadConfig(bytes.NewReader(content)); err != nil {
		return nil, domain.OIDCSettings{}, errors.Wrap(err, "could not parse config file")
	}

	var cfg domain.Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, domain.OIDCSettings{}, errors.Wrap(err, "could not unmarshal config file")
	}

	return v.AllSettings(), cfg.OIDCSettings(), nil
}

// setTomlLine replaces the line that sets key, or else the commented out example
// for it, or else appends a new line.
func setTomlLine(lines []string, key, value string) []string {
	line := key + " = " + value

	for _, prefix := range []string{`(?i)^\s*`, `(?i)^\s*#\s*`} {
		match := regexp.MustCompile(prefix + key + `\s*=`)

		for i := range lines {
			if match.MatchString(lines[i]) {
				lines[i] = line
				return lines
			}
		}
	}

	return append(lines, line)
}
