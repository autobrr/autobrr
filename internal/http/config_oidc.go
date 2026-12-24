// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/go-chi/render"
)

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
	})
}

func (h configHandler) updateOIDC(w http.ResponseWriter, r *http.Request) {
	var data oidcSettingsUpdate
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, errors.Wrap(err, "could not decode json"))
		return
	}

	saved, err := h.cfg.SavedOIDC()
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	settings := domain.OIDCSettings{
		Enabled:             data.Enabled,
		Issuer:              strings.TrimSpace(data.Issuer),
		ClientID:            strings.TrimSpace(data.ClientID),
		ClientSecret:        strings.TrimSpace(data.ClientSecret),
		RedirectURL:         strings.TrimSpace(data.RedirectURL),
		DisableBuiltInLogin: data.DisableBuiltInLogin,
		AutoRedirect:        data.AutoRedirect,
		AllowedSubject:      strings.TrimSpace(data.AllowedSubject),
		AllowedEmail:        strings.TrimSpace(data.AllowedEmail),
	}
	if settings.ClientSecret == "" {
		settings.ClientSecret = saved.ClientSecret
	}
	settings = h.cfg.WithOIDCEnv(settings)

	if err := h.validateOIDC(r, settings); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, err)
		return
	}

	if err := h.cfg.SaveOIDC(settings); err != nil {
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

	if !settings.Enabled {
		return nil
	}

	if err := cfg.ValidateOIDCConfig(); err != nil {
		return err
	}

	if !settings.DisableBuiltInLogin {
		return nil
	}

	running := h.cfg.Config.OIDCSettings()
	if !settings.SameLogin(running) {
		return errors.New("built-in login must stay enabled until you have restarted autobrr and logged in with the new OIDC settings")
	}

	caller, ok := callerFromContext(r.Context())
	if !running.DisableBuiltInLogin && (!ok || caller.Method != domain.AuthMethodOIDC) {
		return errors.New("log in with OIDC before disabling built-in login")
	}

	return nil
}

func (h configHandler) testOIDC(w http.ResponseWriter, r *http.Request) {
	var data struct {
		Issuer string `json:"issuer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, errors.Wrap(err, "could not decode json"))
		return
	}

	if err := h.oidcService.TestIssuer(r.Context(), strings.TrimSpace(data.Issuer)); err != nil {
		h.encoder.StatusError(w, http.StatusBadRequest, err)
		return
	}

	h.encoder.NoContent(w)
}
