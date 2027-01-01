// Copyright (c) 2021 - 2027, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package database

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/errors"
)

// releaseExtra is the release data that actions and macros use but that has no column of its own.
// RawCookie is left out to keep credentials out of the history, and Description because of its size.
type releaseExtra struct {
	MagnetURI        string            `json:"magnet_uri,omitempty"`
	TorrentHash      string            `json:"torrent_hash,omitempty"`
	RawVars          map[string]string `json:"raw_vars,omitempty"`
	Categories       []string          `json:"categories,omitempty"`
	AudioFormat      string            `json:"audio_format,omitempty"`
	Bitrate          string            `json:"bitrate,omitempty"`
	Artists          string            `json:"artists,omitempty"`
	LogScore         int               `json:"log_score,omitzero"`
	HasCue           bool              `json:"has_cue,omitzero"`
	HasLog           bool              `json:"has_log,omitzero"`
	ReleaseTags      string            `json:"release_tags,omitempty"`
	Freeleech        bool              `json:"freeleech,omitzero"`
	FreeleechPercent int               `json:"freeleech_percent,omitzero"`
	Bonus            []string          `json:"bonus,omitempty"`
	RecordLabel      string            `json:"record_label,omitempty"`
	Seeders          int               `json:"seeders,omitzero"`
	Leechers         int               `json:"leechers,omitzero"`
	MetaIMDB         string            `json:"meta_imdb,omitempty"`
	MetaTMDB         int               `json:"meta_tmdb,omitzero"`
	MetaTVDB         int               `json:"meta_tvdb,omitzero"`
	MetaIGDB         int               `json:"meta_igdb,omitzero"`
	PublishDate      time.Time         `json:"publish_date,omitzero"`
}

func marshalReleaseExtra(r *domain.Release) (sql.Null[string], error) {
	extra := releaseExtra{
		MagnetURI:        r.MagnetURI,
		TorrentHash:      r.TorrentHash,
		RawVars:          r.RawVars,
		Categories:       r.Categories,
		AudioFormat:      r.AudioFormat,
		Bitrate:          r.Bitrate,
		Artists:          r.Artists,
		LogScore:         r.LogScore,
		HasCue:           r.HasCue,
		HasLog:           r.HasLog,
		ReleaseTags:      r.ReleaseTags,
		Freeleech:        r.Freeleech,
		FreeleechPercent: r.FreeleechPercent,
		Bonus:            r.Bonus,
		RecordLabel:      r.RecordLabel,
		Seeders:          r.Seeders,
		Leechers:         r.Leechers,
		MetaIMDB:         r.MetaIMDB,
		MetaTMDB:         r.MetaTMDB,
		MetaTVDB:         r.MetaTVDB,
		MetaIGDB:         r.MetaIGDB,
		PublishDate:      r.PublishDate,
	}

	extraJSON, err := json.Marshal(extra)
	if err != nil {
		return sql.Null[string]{}, errors.Wrap(err, "error marshal release extra")
	}

	if string(extraJSON) == "{}" {
		return sql.Null[string]{}, nil
	}

	return toNullString(string(extraJSON)), nil
}

func unmarshalReleaseExtra(extraJSON sql.Null[string], r *domain.Release) error {
	// releases stored before the column was added have no extra
	if !extraJSON.Valid {
		return nil
	}

	var extra releaseExtra
	if err := json.Unmarshal([]byte(extraJSON.V), &extra); err != nil {
		return errors.Wrap(err, "error unmarshal release extra")
	}

	r.MagnetURI = extra.MagnetURI
	r.TorrentHash = extra.TorrentHash
	r.RawVars = extra.RawVars
	r.Categories = extra.Categories
	r.AudioFormat = extra.AudioFormat
	r.Bitrate = extra.Bitrate
	r.Artists = extra.Artists
	r.LogScore = extra.LogScore
	r.HasCue = extra.HasCue
	r.HasLog = extra.HasLog
	r.ReleaseTags = extra.ReleaseTags
	r.Freeleech = extra.Freeleech
	r.FreeleechPercent = extra.FreeleechPercent
	r.Bonus = extra.Bonus
	r.RecordLabel = extra.RecordLabel
	r.Seeders = extra.Seeders
	r.Leechers = extra.Leechers
	r.MetaIMDB = extra.MetaIMDB
	r.MetaTMDB = extra.MetaTMDB
	r.MetaTVDB = extra.MetaTVDB
	r.MetaIGDB = extra.MetaIGDB
	r.PublishDate = extra.PublishDate

	return nil
}
