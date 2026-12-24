// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/go-chi/render"
)

type issuerTester interface {
	TestIssuer(ctx context.Context, issuer string) error
}

type userCounter interface {
	GetUserCount(ctx context.Context) (int, error)
}

type oidcSettingsJson struct {
	Enabled             bool   `json:"enabled"`
	Issuer              string `json:"issuer"`
	ClientID            string `json:"client_id"`
	RedirectURL         string `json:"redirect_url"`
	DisableBuiltInLogin bool   `json:"disable_built_in_login"`
	AutoRedirect        bool   `json:"auto_redirect"`
	AllowedSubject      string `json:"allowed_subject"`
	AllowedEmail        string `json:"allowed_email"`
}

type oidcSettingsResponse struct {
	oidcSettingsJson

	// ClientSecretSet stands in for the secret, which is never sent back.
	ClientSecretSet bool `json:"client_secret_set"`
	// EnvOverrides names the environment variable behind each setting it controls.
	EnvOverrides map[string]string `json:"env_overrides"`
	// RestartRequired is set while the saved settings differ from the running ones.
	RestartRequired bool `json:"restart_required"`
	// CanDisableBuiltInLogin is set once a login has proven the running settings.
	CanDisableBuiltInLogin bool `json:"can_disable_built_in_login"`
}

type oidcSettingsUpdate struct {
	oidcSettingsJson

	// ClientSecret keeps the saved secret when empty.
	ClientSecret string `json:"client_secret"`
}

func (h configHandler) getOIDC(w http.ResponseWriter, r *http.Request) {
	saved, err := h.cfg.SavedOIDC()
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	render.JSON(w, r, oidcSettingsResponse{
		oidcSettingsJson: oidcSettingsJson{
			Enabled:             saved.Enabled,
			Issuer:              saved.Issuer,
			ClientID:            saved.ClientID,
			RedirectURL:         saved.RedirectURL,
			DisableBuiltInLogin: saved.DisableBuiltInLogin,
			AutoRedirect:        saved.AutoRedirect,
			AllowedSubject:      saved.AllowedSubject,
			AllowedEmail:        saved.AllowedEmail,
		},
		ClientSecretSet: saved.ClientSecret != "",
		EnvOverrides:    h.cfg.OIDCEnvOverrides(),
		RestartRequired: saved != h.cfg.Config.OIDCSettings(),

		CanDisableBuiltInLogin: h.canDisableBuiltInLogin(r),
	})
}

func (h configHandler) updateOIDC(w http.ResponseWriter, r *http.Request) {
	var data oidcSettingsUpdate
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, errors.Wrap(err, "could not decode json"))
		return
	}

	settings := domain.OIDCSettings{
		Enabled:             data.Enabled,
		Issuer:              strings.TrimSpace(data.Issuer),
		ClientID:            data.ClientID,
		ClientSecret:        data.ClientSecret,
		RedirectURL:         strings.TrimSpace(data.RedirectURL),
		DisableBuiltInLogin: data.DisableBuiltInLogin,
		AutoRedirect:        data.AutoRedirect,
		AllowedSubject:      strings.TrimSpace(data.AllowedSubject),
		AllowedEmail:        strings.TrimSpace(data.AllowedEmail),
	}

	var invalid error
	err := h.cfg.UpdateOIDC(func(saved domain.OIDCSettings) (domain.OIDCSettings, error) {
		if strings.TrimSpace(settings.ClientSecret) == "" {
			settings.ClientSecret = saved.ClientSecret
		}
		settings = h.cfg.WithOIDCEnv(settings)
		invalid = h.validateOIDC(r, settings)

		return settings, invalid
	})
	if invalid != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, invalid)
		return
	}
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	h.encoder.NoContent(w)
}

// validateOIDC rejects settings that would stop autobrr from starting, or that
// could leave no way to log in after the restart.
func (h configHandler) validateOIDC(r *http.Request, settings domain.OIDCSettings) error {
	cfg := h.cfg.Config.WithOIDCSettings(settings)

	if err := cfg.ValidateAuthConfig(); err != nil {
		return err
	}

	if cfg.AuthCapabilities().Onboarding && !h.cfg.Config.AuthCapabilities().Onboarding {
		count, err := h.userCounter.GetUserCount(r.Context())
		if err != nil {
			return errors.Wrap(err, "could not check for a local user")
		}
		if count == 0 {
			return errors.New("without a local user, disabling OIDC would let anyone create the admin account: run autobrrctl create-user first")
		}
	}

	if !settings.Enabled {
		return nil
	}

	if err := cfg.ValidateOIDCConfig(); err != nil {
		return err
	}

	if !settings.DisableBuiltInLogin {
		return nil
	}

	if !settings.SameLogin(h.cfg.Config.OIDCSettings()) {
		return errors.New("built-in login must stay enabled until you have restarted autobrr and logged in with the new OIDC settings")
	}

	if !h.canDisableBuiltInLogin(r) {
		return errors.New("log in with OIDC again before disabling built-in login")
	}

	return nil
}

// canDisableBuiltInLogin reports whether OIDC login is known to work with the
// running settings. Sessions outlive restarts, so only a login made since the
// start, when those settings were loaded, counts.
func (h configHandler) canDisableBuiltInLogin(r *http.Request) bool {
	if h.cfg.Config.OIDCDisableBuiltInLogin {
		return true
	}

	caller, ok := callerFromContext(r.Context())

	return ok && caller.Method == domain.AuthMethodOIDC && caller.LoginAt > h.startedAt
}

func (h configHandler) testOIDC(w http.ResponseWriter, r *http.Request) {
	var data struct {
		Issuer string `json:"issuer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, errors.Wrap(err, "could not decode json"))
		return
	}

	if err := h.issuerTester.TestIssuer(r.Context(), strings.TrimSpace(data.Issuer)); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, err)
		return
	}

	h.encoder.NoContent(w)
}
