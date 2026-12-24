// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package http

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/autobrr/autobrr/internal/config"
	"github.com/autobrr/autobrr/internal/domain"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
)

type configJson struct {
	Application      string                  `json:"application"`
	ConfigDir        string                  `json:"config_dir"`
	Database         string                  `json:"database"`
	Host             string                  `json:"host"`
	Port             int                     `json:"port"`
	LogLevel         string                  `json:"log_level"`
	LogPath          string                  `json:"log_path"`
	LogMaxSize       int                     `json:"log_max_size"`
	LogMaxBackups    int                     `json:"log_max_backups"`
	BaseURL          string                  `json:"base_url"`
	CheckForUpdates  bool                    `json:"check_for_updates"`
	AuthMode         domain.AuthMode         `json:"auth_mode"`
	AuthCapabilities domain.AuthCapabilities `json:"auth_capabilities"`
	AuthLogoutURL    string                  `json:"auth_logout_url,omitempty"`
	Version          string                  `json:"version"`
	Commit           string                  `json:"commit"`
	Date             string                  `json:"date"`
}

type buildInfo struct {
	version string
	commit  string
	date    string
}

type configHandler struct {
	encoder encoder

	cfg         *config.AppConfig
	versionInfo buildInfo

	issuerTester issuerTester
	userCounter  userCounter
	startedAt    int64
}

func newConfigHandler(encoder encoder, versionInfo buildInfo, cfg *config.AppConfig, issuerTester issuerTester, userCounter userCounter) *configHandler {
	return &configHandler{
		encoder:     encoder,
		cfg:         cfg,
		versionInfo: versionInfo,

		issuerTester: issuerTester,
		userCounter:  userCounter,
		startedAt:    time.Now().Unix(),
	}
}

func (h configHandler) Routes(r chi.Router) {
	r.With(requireScope(domain.APIResourceConfig, domain.APIAccessRead)).Get("/", h.getConfig)
	// the config file holds login settings, so writing it would let a key widen its own access
	r.With(requireUser).Patch("/", h.updateConfig)

	r.Route("/oidc", func(r chi.Router) {
		r.Use(requireUser)
		// a page on a sibling domain can post JSON as text/plain without a preflight
		r.Use(middleware.AllowContentType("application/json"))

		r.Get("/", h.getOIDC)
		r.Put("/", h.updateOIDC)
		r.Post("/test", h.testOIDC)
	})
}

func (h configHandler) getConfig(w http.ResponseWriter, r *http.Request) {
	conf := configJson{
		ConfigDir:        h.cfg.Config.ConfigPath,
		Host:             h.cfg.Config.Host,
		Port:             h.cfg.Config.Port,
		LogLevel:         h.cfg.Config.LogLevel,
		LogPath:          h.cfg.Config.LogPath,
		LogMaxSize:       h.cfg.Config.LogMaxSize,
		LogMaxBackups:    h.cfg.Config.LogMaxBackups,
		BaseURL:          h.cfg.Config.BaseURL,
		Database:         h.cfg.Config.DatabaseType,
		CheckForUpdates:  h.cfg.Config.CheckForUpdates,
		AuthMode:         h.cfg.Config.AuthMode(),
		AuthCapabilities: h.cfg.Config.AuthCapabilities(),
		Version:          h.versionInfo.version,
		Commit:           h.versionInfo.commit,
		Date:             h.versionInfo.date,
	}

	// only validated in forward mode, so never handed to the UI in another
	if conf.AuthMode == domain.AuthModeForward {
		conf.AuthLogoutURL = h.cfg.Config.AuthLogoutURL
	}

	ex, err := os.Executable()
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	conf.Application = ex

	absPath, err := filepath.Abs(h.cfg.Config.ConfigPath)
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	conf.ConfigDir = absPath

	render.JSON(w, r, conf)
}

func (h configHandler) updateConfig(w http.ResponseWriter, r *http.Request) {
	var data domain.ConfigUpdate

	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		h.encoder.Error(w, err)
		return
	}

	if data.CheckForUpdates != nil {
		h.cfg.Config.CheckForUpdates = *data.CheckForUpdates
	}

	if data.LogLevel != nil {
		h.cfg.Config.LogLevel = *data.LogLevel
	}

	if data.LogPath != nil {
		h.cfg.Config.LogPath = *data.LogPath
	}

	if err := h.cfg.UpdateConfig(); err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, errorResponse{
			Message: err.Error(),
			Status:  http.StatusInternalServerError,
		})
		return
	}

	render.NoContent(w, r)
}
