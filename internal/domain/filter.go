// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package domain

import (
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/autobrr/autobrr/pkg/errors"
	"github.com/autobrr/autobrr/pkg/sanitize"
	"github.com/autobrr/autobrr/pkg/wildcard"
	"github.com/autobrr/go-cache/regexcache"

	"github.com/dustin/go-humanize"
	"github.com/go-andiamo/splitter"
)

// FilterDownloads holds the download count within the filter's enforcement
// window; for EVER the window is the filter's lifetime.
type FilterDownloads struct {
	PeriodCount int `json:"period_count"`
}

func (f *FilterDownloads) String() string {
	return fmt.Sprintf("Period: %d", f.PeriodCount)
}

// FilterMaxDownloadsWindowType selects how the download window is anchored:
// FIXED resets at calendar boundaries, ROLLING slides over the last period units.
type FilterMaxDownloadsWindowType string

const (
	FilterMaxDownloadsWindowFixed   FilterMaxDownloadsWindowType = "FIXED"
	FilterMaxDownloadsWindowRolling FilterMaxDownloadsWindowType = "ROLLING"
)

type FilterMaxDownloadsUnit string

const (
	FilterMaxDownloadsMinute FilterMaxDownloadsUnit = "MINUTE"
	FilterMaxDownloadsHour   FilterMaxDownloadsUnit = "HOUR"
	FilterMaxDownloadsDay    FilterMaxDownloadsUnit = "DAY"
	FilterMaxDownloadsWeek   FilterMaxDownloadsUnit = "WEEK"
	FilterMaxDownloadsMonth  FilterMaxDownloadsUnit = "MONTH"
	FilterMaxDownloadsEver   FilterMaxDownloadsUnit = "EVER"
)

// MaxPeriod returns the longest rolling window in the unit, 10 years. SQLite
// yields NULL for dates it can't represent, and a NULL window start counts no
// downloads, so an unbounded period would turn the limit off.
func (u FilterMaxDownloadsUnit) MaxPeriod() int {
	switch u {
	case FilterMaxDownloadsMinute:
		return 10 * 365 * 24 * 60
	case FilterMaxDownloadsHour:
		return 10 * 365 * 24
	case FilterMaxDownloadsDay:
		return 10 * 365
	case FilterMaxDownloadsWeek:
		return 10 * 52
	case FilterMaxDownloadsMonth:
		return 10 * 12
	}

	return math.MaxInt32
}

// MaxDownloadsPeriodNormalized is the rolling window multiplier clamped between
// 1 and the unit's MaxPeriod; FIXED windows always span a single unit.
func (f *Filter) MaxDownloadsPeriodNormalized() int {
	if f.MaxDownloadsWindowType != FilterMaxDownloadsWindowRolling || f.MaxDownloadsPeriod <= 0 {
		return 1
	}

	return min(f.MaxDownloadsPeriod, f.MaxDownloadsUnit.MaxPeriod())
}

// DownloadPeriod returns the rolling window size and its unit keyword, with
// WEEK folded into days. Callers must handle FilterMaxDownloadsEver separately.
func (f *Filter) DownloadPeriod() (int, string) {
	period := f.MaxDownloadsPeriodNormalized()

	switch f.MaxDownloadsUnit {
	case FilterMaxDownloadsMinute:
		return period, "minutes"
	case FilterMaxDownloadsHour:
		return period, "hours"
	case FilterMaxDownloadsDay:
		return period, "days"
	case FilterMaxDownloadsWeek:
		return period * 7, "days"
	case FilterMaxDownloadsMonth:
		return period, "months"
	}

	return 1, "days"
}

type SmartEpisodeParams struct {
	Title   string
	Season  int
	Episode int
	Year    int
	Month   int
	Day     int
	Repack  bool
	Proper  bool
	Group   string
}

func (p *SmartEpisodeParams) IsDailyEpisode() bool {
	return p.Year != 0 && p.Month != 0 && p.Day != 0
}

type FilterQueryParams struct {
	Sort    map[string]string
	Filters struct {
		Indexers []string
	}
	Search string
}

type Filter struct {
	ID                        int                          `json:"id"`
	Name                      string                       `json:"name"`
	Enabled                   bool                         `json:"enabled"`
	CreatedAt                 time.Time                    `json:"created_at"`
	UpdatedAt                 time.Time                    `json:"updated_at"`
	MinSize                   string                       `json:"min_size,omitempty"`
	MaxSize                   string                       `json:"max_size,omitempty"`
	Delay                     int                          `json:"delay,omitempty"`
	Priority                  int32                        `json:"priority"`
	MaxDownloads              int                          `json:"max_downloads,omitempty"`
	MaxDownloadsUnit          FilterMaxDownloadsUnit       `json:"max_downloads_unit,omitempty"`
	MaxDownloadsPeriod        int                          `json:"max_downloads_period,omitempty"`
	MaxDownloadsWindowType    FilterMaxDownloadsWindowType `json:"max_downloads_window_type,omitempty"`
	MatchReleases             string                       `json:"match_releases,omitempty"`
	ExceptReleases            string                       `json:"except_releases,omitempty"`
	UseRegex                  bool                         `json:"use_regex,omitempty"`
	MatchReleaseGroups        string                       `json:"match_release_groups,omitempty"`
	ExceptReleaseGroups       string                       `json:"except_release_groups,omitempty"`
	AnnounceTypes             []string                     `json:"announce_types,omitempty"`
	Scene                     bool                         `json:"scene,omitempty"`
	Origins                   []string                     `json:"origins,omitempty"`
	ExceptOrigins             []string                     `json:"except_origins,omitempty"`
	Bonus                     []string                     `json:"bonus,omitempty"`
	Freeleech                 bool                         `json:"freeleech,omitempty"`
	FreeleechPercent          string                       `json:"freeleech_percent,omitempty"`
	SmartEpisode              bool                         `json:"smart_episode"`
	Shows                     string                       `json:"shows,omitempty"`
	Seasons                   string                       `json:"seasons,omitempty"`
	Episodes                  string                       `json:"episodes,omitempty"`
	Resolutions               []string                     `json:"resolutions,omitempty"` // SD, 480i, 480p, 576p, 720p, 810p, 1080i, 1080p.
	Codecs                    []string                     `json:"codecs,omitempty"`      // XviD, DivX, x264, h.264 (or h264), mpeg2 (or mpeg-2), VC-1 (or VC1), WMV, Remux, h.264 Remux (or h264 Remux), VC-1 Remux (or VC1 Remux).
	Sources                   []string                     `json:"sources,omitempty"`     // DSR, PDTV, HDTV, HR.PDTV, HR.HDTV, DVDRip, DVDScr, BDr, BD5, BD9, BDRip, BRRip, DVDR, MDVDR, HDDVD, HDDVDRip, BluRay, WEB-DL, TVRip, CAM, R5, TELESYNC, TS, TELECINE, TC. TELESYNC and TS are synonyms (you don't need both). Same for TELECINE and TC
	Containers                []string                     `json:"containers,omitempty"`
	MatchHDR                  []string                     `json:"match_hdr,omitempty"`
	ExceptHDR                 []string                     `json:"except_hdr,omitempty"`
	MatchOther                []string                     `json:"match_other,omitempty"`
	ExceptOther               []string                     `json:"except_other,omitempty"`
	Years                     string                       `json:"years,omitempty"`
	Months                    string                       `json:"months,omitempty"`
	Days                      string                       `json:"days,omitempty"`
	Artists                   string                       `json:"artists,omitempty"`
	Albums                    string                       `json:"albums,omitempty"`
	MatchReleaseTypes         []string                     `json:"match_release_types,omitempty"` // Album,Single,EP
	ExceptReleaseTypes        string                       `json:"except_release_types,omitempty"`
	Formats                   []string                     `json:"formats,omitempty"` // MP3, FLAC, Ogg, AAC, AC3, DTS, DSD
	Quality                   []string                     `json:"quality,omitempty"` // 192, 320, APS (VBR), V2 (VBR), V1 (VBR), APX (VBR), V0 (VBR), q8.x (VBR), Lossless, 24bit Lossless, DSD64, DSD128, DSD256, DSD512, Other
	Media                     []string                     `json:"media,omitempty"`   // CD, DVD, Vinyl, Soundboard, SACD, DAT, Cassette, WEB, Other
	PerfectFlac               bool                         `json:"perfect_flac,omitempty"`
	Cue                       bool                         `json:"cue,omitempty"`
	Log                       bool                         `json:"log,omitempty"`
	LogScore                  int                          `json:"log_score,omitempty"`
	MatchCategories           string                       `json:"match_categories,omitempty"`
	ExceptCategories          string                       `json:"except_categories,omitempty"`
	MatchUploaders            string                       `json:"match_uploaders,omitempty"`
	ExceptUploaders           string                       `json:"except_uploaders,omitempty"`
	MatchRecordLabels         string                       `json:"match_record_labels,omitempty"`
	ExceptRecordLabels        string                       `json:"except_record_labels,omitempty"`
	MatchLanguage             []string                     `json:"match_language,omitempty"`
	ExceptLanguage            []string                     `json:"except_language,omitempty"`
	Tags                      string                       `json:"tags,omitempty"`
	ExceptTags                string                       `json:"except_tags,omitempty"`
	TagsAny                   string                       `json:"tags_any,omitempty"`
	ExceptTagsAny             string                       `json:"except_tags_any,omitempty"`
	TagsMatchLogic            string                       `json:"tags_match_logic,omitempty"`
	ExceptTagsMatchLogic      string                       `json:"except_tags_match_logic,omitempty"`
	MatchReleaseTags          string                       `json:"match_release_tags,omitempty"`
	ExceptReleaseTags         string                       `json:"except_release_tags,omitempty"`
	UseRegexReleaseTags       bool                         `json:"use_regex_release_tags,omitempty"`
	MatchDescription          string                       `json:"match_description,omitempty"`
	ExceptDescription         string                       `json:"except_description,omitempty"`
	UseRegexDescription       bool                         `json:"use_regex_description,omitempty"`
	MinSeeders                int                          `json:"min_seeders,omitempty"`
	MaxSeeders                int                          `json:"max_seeders,omitempty"`
	MinLeechers               int                          `json:"min_leechers,omitempty"`
	MaxLeechers               int                          `json:"max_leechers,omitempty"`
	ActionsCount              int                          `json:"actions_count"`
	ActionsEnabledCount       int                          `json:"actions_enabled_count"`
	IsAutoUpdated             bool                         `json:"is_auto_updated"`
	Actions                   []*Action                    `json:"actions,omitempty"`
	External                  []FilterExternal             `json:"external,omitempty"`
	Indexers                  []Indexer                    `json:"indexers"`
	ReleaseProfileDuplicateID int64                        `json:"release_profile_duplicate_id,omitempty"`
	DuplicateHandling         *DuplicateReleaseProfile     `json:"release_profile_duplicate"`
	Downloads                 *FilterDownloads             `json:"downloads,omitempty"`
	Notifications             []FilterNotification         `json:"notifications,omitempty"`
	Rejections                []string                     `json:"-"`
	RejectReasons             *RejectionReasons            `json:"-"`
}

type FilterExternalOnError string

const (
	FilterExternalOnErrorContinue FilterExternalOnError = "CONTINUE"
	FilterExternalOnErrorReject   FilterExternalOnError = "REJECT"
)

type FilterExternal struct {
	ID                       int                   `json:"id"`
	Name                     string                `json:"name"`
	Index                    int                   `json:"index"`
	Type                     FilterExternalType    `json:"type"`
	Enabled                  bool                  `json:"enabled"`
	ExecCmd                  string                `json:"exec_cmd,omitempty"`
	ExecArgs                 string                `json:"exec_args,omitempty"`
	ExecExpectStatus         int                   `json:"exec_expect_status,omitempty"`
	WebhookHost              string                `json:"webhook_host,omitempty"`
	WebhookMethod            string                `json:"webhook_method,omitempty"`
	WebhookData              string                `json:"webhook_data,omitempty"`
	WebhookHeaders           string                `json:"webhook_headers,omitempty"`
	WebhookExpectStatus      int                   `json:"webhook_expect_status,omitempty"`
	WebhookRetryStatus       string                `json:"webhook_retry_status,omitempty"`
	WebhookRetryAttempts     int                   `json:"webhook_retry_attempts,omitempty"`
	WebhookRetryDelaySeconds int                   `json:"webhook_retry_delay_seconds,omitempty"`
	OnError                  FilterExternalOnError `json:"on_error"`
	FilterId                 int                   `json:"-"`
}

// macroFields returns the external filter fields that get macro expanded and
// could reference the torrent file.
func (f FilterExternal) macroFields() []string {
	return []string{f.ExecArgs, f.WebhookData}
}

// NeedTorrentDownloaded check if the external filter needs the torrent contents.
// This is a superset of NeedTorrentTmpFile since a tmp file can only be written
// once we hold the contents.
func (f FilterExternal) NeedTorrentDownloaded() bool {
	return containsAnyMacro(f.macroFields(), "TorrentPathName", "TorrentTmpFile", "TorrentDataRawBytes", "TorrentHash")
}

// NeedTorrentTmpFile check if the external filter needs the torrent written to
// disk. The torrent is otherwise kept in memory, so only the path macros need
// an actual file to hand to the script or webhook.
func (f FilterExternal) NeedTorrentTmpFile() bool {
	return containsAnyMacro(f.macroFields(), "TorrentPathName", "TorrentTmpFile")
}

type FilterExternalType string

const (
	ExternalFilterTypeExec    FilterExternalType = "EXEC"
	ExternalFilterTypeWebhook FilterExternalType = "WEBHOOK"
)

// FilterExternalTestResult is the outcome of running one external filter
// against a sample release from the filter form. Status holds the exit code
// for scripts and the HTTP status code for webhooks.
type FilterExternalTestResult struct {
	Type         FilterExternalType `json:"type"`
	Success      bool               `json:"success"`
	Status       int                `json:"status"`
	ExpectStatus int                `json:"expect_status"`
	Output       string             `json:"output"`
	Error        string             `json:"error,omitempty"`
	DurationMs   int64              `json:"duration_ms"`
}

type FilterNotification struct {
	FilterID       int      `json:"filter_id"`
	FilterName     string   `json:"filter_name"`
	NotificationID int      `json:"notification_id"`
	Events         []string `json:"events"`
}

func (f FilterNotification) EventEnabled(event string) bool {
	return slices.Contains(f.Events, event)
}

type FilterUpdate struct {
	ID                        int                           `json:"id"`
	Name                      *string                       `json:"name,omitempty"`
	Enabled                   *bool                         `json:"enabled,omitempty"`
	MinSize                   *string                       `json:"min_size,omitempty"`
	MaxSize                   *string                       `json:"max_size,omitempty"`
	Delay                     *int                          `json:"delay,omitempty"`
	Priority                  *int32                        `json:"priority,omitempty"`
	AnnounceTypes             *[]string                     `json:"announce_types,omitempty"`
	MaxDownloads              *int                          `json:"max_downloads,omitempty"`
	MaxDownloadsUnit          *FilterMaxDownloadsUnit       `json:"max_downloads_unit,omitempty"`
	MaxDownloadsPeriod        *int                          `json:"max_downloads_period,omitempty"`
	MaxDownloadsWindowType    *FilterMaxDownloadsWindowType `json:"max_downloads_window_type,omitempty"`
	MatchReleases             *string                       `json:"match_releases,omitempty"`
	ExceptReleases            *string                       `json:"except_releases,omitempty"`
	UseRegex                  *bool                         `json:"use_regex,omitempty"`
	MatchReleaseGroups        *string                       `json:"match_release_groups,omitempty"`
	ExceptReleaseGroups       *string                       `json:"except_release_groups,omitempty"`
	MatchReleaseTags          *string                       `json:"match_release_tags,omitempty"`
	ExceptReleaseTags         *string                       `json:"except_release_tags,omitempty"`
	UseRegexReleaseTags       *bool                         `json:"use_regex_release_tags,omitempty"`
	MatchDescription          *string                       `json:"match_description,omitempty"`
	ExceptDescription         *string                       `json:"except_description,omitempty"`
	UseRegexDescription       *bool                         `json:"use_regex_description,omitempty"`
	Scene                     *bool                         `json:"scene,omitempty"`
	Origins                   *[]string                     `json:"origins,omitempty"`
	ExceptOrigins             *[]string                     `json:"except_origins,omitempty"`
	Bonus                     *[]string                     `json:"bonus,omitempty"`
	Freeleech                 *bool                         `json:"freeleech,omitempty"`
	FreeleechPercent          *string                       `json:"freeleech_percent,omitempty"`
	SmartEpisode              *bool                         `json:"smart_episode,omitempty"`
	Shows                     *string                       `json:"shows,omitempty"`
	Seasons                   *string                       `json:"seasons,omitempty"`
	Episodes                  *string                       `json:"episodes,omitempty"`
	Resolutions               *[]string                     `json:"resolutions,omitempty"` // SD, 480i, 480p, 576p, 720p, 810p, 1080i, 1080p.
	Codecs                    *[]string                     `json:"codecs,omitempty"`      // XviD, DivX, x264, h.264 (or h264), mpeg2 (or mpeg-2), VC-1 (or VC1), WMV, Remux, h.264 Remux (or h264 Remux), VC-1 Remux (or VC1 Remux).
	Sources                   *[]string                     `json:"sources,omitempty"`     // DSR, PDTV, HDTV, HR.PDTV, HR.HDTV, DVDRip, DVDScr, BDr, BD5, BD9, BDRip, BRRip, DVDR, MDVDR, HDDVD, HDDVDRip, BluRay, WEB-DL, TVRip, CAM, R5, TELESYNC, TS, TELECINE, TC. TELESYNC and TS are synonyms (you don't need both). Same for TELECINE and TC
	Containers                *[]string                     `json:"containers,omitempty"`
	MatchHDR                  *[]string                     `json:"match_hdr,omitempty"`
	ExceptHDR                 *[]string                     `json:"except_hdr,omitempty"`
	MatchOther                *[]string                     `json:"match_other,omitempty"`
	ExceptOther               *[]string                     `json:"except_other,omitempty"`
	Years                     *string                       `json:"years,omitempty"`
	Months                    *string                       `json:"months,omitempty"`
	Days                      *string                       `json:"days,omitempty"`
	Artists                   *string                       `json:"artists,omitempty"`
	Albums                    *string                       `json:"albums,omitempty"`
	MatchReleaseTypes         *[]string                     `json:"match_release_types,omitempty"` // Album,Single,EP
	ExceptReleaseTypes        *string                       `json:"except_release_types,omitempty"`
	Formats                   *[]string                     `json:"formats,omitempty"` // MP3, FLAC, Ogg, AAC, AC3, DTS, DSD
	Quality                   *[]string                     `json:"quality,omitempty"` // 192, 320, APS (VBR), V2 (VBR), V1 (VBR), APX (VBR), V0 (VBR), q8.x (VBR), Lossless, 24bit Lossless, DSD64, DSD128, DSD256, DSD512, Other
	Media                     *[]string                     `json:"media,omitempty"`   // CD, DVD, Vinyl, Soundboard, SACD, DAT, Cassette, WEB, Other
	PerfectFlac               *bool                         `json:"perfect_flac,omitempty"`
	Cue                       *bool                         `json:"cue,omitempty"`
	Log                       *bool                         `json:"log,omitempty"`
	LogScore                  *int                          `json:"log_score,omitempty"`
	MatchCategories           *string                       `json:"match_categories,omitempty"`
	ExceptCategories          *string                       `json:"except_categories,omitempty"`
	MatchUploaders            *string                       `json:"match_uploaders,omitempty"`
	ExceptUploaders           *string                       `json:"except_uploaders,omitempty"`
	MatchRecordLabels         *string                       `json:"match_record_labels,omitempty"`
	ExceptRecordLabels        *string                       `json:"except_record_labels,omitempty"`
	MatchLanguage             *[]string                     `json:"match_language,omitempty"`
	ExceptLanguage            *[]string                     `json:"except_language,omitempty"`
	Tags                      *string                       `json:"tags,omitempty"`
	ExceptTags                *string                       `json:"except_tags,omitempty"`
	TagsAny                   *string                       `json:"tags_any,omitempty"`
	ExceptTagsAny             *string                       `json:"except_tags_any,omitempty"`
	TagsMatchLogic            *string                       `json:"tags_match_logic,omitempty"`
	ExceptTagsMatchLogic      *string                       `json:"except_tags_match_logic,omitempty"`
	MinSeeders                *int                          `json:"min_seeders,omitempty"`
	MaxSeeders                *int                          `json:"max_seeders,omitempty"`
	MinLeechers               *int                          `json:"min_leechers,omitempty"`
	MaxLeechers               *int                          `json:"max_leechers,omitempty"`
	ReleaseProfileDuplicateID *int64                        `json:"release_profile_duplicate_id,omitempty"`
	Actions                   []*Action                     `json:"actions,omitempty"`
	External                  []FilterExternal              `json:"external,omitempty"`
	Indexers                  []Indexer                     `json:"indexers,omitempty"`
	Notifications             []FilterNotification          `json:"notifications,omitempty"`
}

// Validate checks the numeric fields set on the partial update.
func (f *FilterUpdate) Validate() error {
	filter := Filter{Actions: f.Actions, External: f.External}

	for _, field := range []struct{ dst, src *int }{
		{&filter.Delay, f.Delay},
		{&filter.MaxDownloads, f.MaxDownloads},
		{&filter.MaxDownloadsPeriod, f.MaxDownloadsPeriod},
		{&filter.LogScore, f.LogScore},
		{&filter.MinSeeders, f.MinSeeders},
		{&filter.MaxSeeders, f.MaxSeeders},
		{&filter.MinLeechers, f.MinLeechers},
		{&filter.MaxLeechers, f.MaxLeechers},
	} {
		if field.src != nil {
			*field.dst = *field.src
		}
	}

	return filter.validateNumbers()
}

// ValidateDownloadPeriod checks the rolling window that results from applying
// the partial update to the current filter.
func (f *FilterUpdate) ValidateDownloadPeriod(current *Filter) error {
	if f.MaxDownloadsPeriod == nil && f.MaxDownloadsUnit == nil && f.MaxDownloadsWindowType == nil {
		return nil
	}

	filter := Filter{
		MaxDownloadsPeriod:     current.MaxDownloadsPeriod,
		MaxDownloadsUnit:       current.MaxDownloadsUnit,
		MaxDownloadsWindowType: current.MaxDownloadsWindowType,
	}

	if f.MaxDownloadsPeriod != nil {
		filter.MaxDownloadsPeriod = *f.MaxDownloadsPeriod
	}

	if f.MaxDownloadsUnit != nil {
		filter.MaxDownloadsUnit = *f.MaxDownloadsUnit
	}

	if f.MaxDownloadsWindowType != nil {
		filter.MaxDownloadsWindowType = *f.MaxDownloadsWindowType
	}

	return filter.validateDownloadPeriod()
}

type numericField struct {
	name  string
	value int64
	min   int64
}

// validateNumbers rejects values that do not fit the INTEGER columns. SQLite
// stores them anyway, while Postgres errors halfway through saving the filter.
// The fields stay signed in Go so stored negative values can still be read.
func (f *Filter) validateNumbers() error {
	fields := []numericField{
		{name: "delay", value: int64(f.Delay)},
		{name: "max_downloads", value: int64(f.MaxDownloads)},
		{name: "max_downloads_period", value: int64(f.MaxDownloadsPeriod)},
		{name: "log_score", value: int64(f.LogScore)},
		{name: "min_seeders", value: int64(f.MinSeeders)},
		{name: "max_seeders", value: int64(f.MaxSeeders)},
		{name: "min_leechers", value: int64(f.MinLeechers)},
		{name: "max_leechers", value: int64(f.MaxLeechers)},
	}

	for i, external := range f.External {
		prefix := fmt.Sprintf("external[%d].", i)
		fields = append(fields,
			numericField{name: prefix + "exec_expect_status", value: int64(external.ExecExpectStatus), min: math.MinInt32},
			numericField{name: prefix + "webhook_expect_status", value: int64(external.WebhookExpectStatus)},
			numericField{name: prefix + "webhook_retry_attempts", value: int64(external.WebhookRetryAttempts)},
			numericField{name: prefix + "webhook_retry_delay_seconds", value: int64(external.WebhookRetryDelaySeconds)},
		)
	}

	for i, action := range f.Actions {
		prefix := fmt.Sprintf("actions[%d].", i)
		fields = append(fields,
			numericField{name: prefix + "limit_upload_speed", value: action.LimitUploadSpeed},
			numericField{name: prefix + "limit_download_speed", value: action.LimitDownloadSpeed},
			numericField{name: prefix + "limit_seed_time", value: action.LimitSeedTime},
			numericField{name: prefix + "reannounce_interval", value: action.ReAnnounceInterval},
			numericField{name: prefix + "reannounce_max_attempts", value: action.ReAnnounceMaxAttempts},
		)
	}

	for _, field := range fields {
		if field.value < field.min || field.value > math.MaxInt32 {
			return errors.Wrap(ErrFilterValueOutOfRange, "validation: %s must be between %d and %d, got %d", field.name, field.min, math.MaxInt32, field.value)
		}
	}

	return nil
}

// validateDownloadPeriod only applies to ROLLING windows, the period is unused
// and hidden in the UI for FIXED ones.
func (f *Filter) validateDownloadPeriod() error {
	if f.MaxDownloadsWindowType != FilterMaxDownloadsWindowRolling {
		return nil
	}

	if limit := f.MaxDownloadsUnit.MaxPeriod(); f.MaxDownloadsPeriod > limit {
		return errors.Wrap(ErrFilterValueOutOfRange, "validation: max_downloads_period must be between 1 and %d for unit %s, got %d", limit, f.MaxDownloadsUnit, f.MaxDownloadsPeriod)
	}

	return nil
}

func (f *Filter) Validate() error {
	if f.Name == "" {
		return errors.New("validation: name can't be empty")
	}

	if err := f.validateNumbers(); err != nil {
		return err
	}

	if err := f.validateDownloadPeriod(); err != nil {
		return err
	}

	if _, _, err := f.parsedSizeLimits(); err != nil {
		return fmt.Errorf("error validating filter size limits: %w", err)
	}

	switch f.MaxDownloadsUnit {
	case "", FilterMaxDownloadsMinute, FilterMaxDownloadsHour, FilterMaxDownloadsDay, FilterMaxDownloadsWeek, FilterMaxDownloadsMonth, FilterMaxDownloadsEver:
	default:
		return errors.New("validation: invalid max downloads unit: %s", f.MaxDownloadsUnit)
	}

	switch f.MaxDownloadsWindowType {
	case "", FilterMaxDownloadsWindowFixed, FilterMaxDownloadsWindowRolling:
	default:
		return errors.New("validation: invalid max downloads window type: %s", f.MaxDownloadsWindowType)
	}

	for _, external := range f.External {
		if external.Type == ExternalFilterTypeExec {
			if external.ExecCmd != "" && external.Enabled {
				// check if program exists
				_, err := exec.LookPath(external.ExecCmd)
				if err != nil {
					return errors.Wrap(err, "could not find external exec command: %s", external.ExecCmd)
				}
			}
		}
	}

	for _, action := range f.Actions {
		if action.Type == ActionTypeExec {
			if action.ExecCmd != "" && action.Enabled {
				// check if program exists
				_, err := exec.LookPath(action.ExecCmd)
				if err != nil {
					return errors.Wrap(err, "could not find action exec command: %s", action.ExecCmd)
				}
			}
		}
	}

	return nil
}

func (f *Filter) Sanitize() error {
	f.Shows = sanitize.FilterString(f.Shows)

	if !f.UseRegex {
		f.MatchReleases = sanitize.FilterString(f.MatchReleases)
		f.ExceptReleases = sanitize.FilterString(f.ExceptReleases)
	}

	if !f.UseRegexDescription {
		f.MatchDescription = sanitize.FilterString(f.MatchDescription)
		f.ExceptDescription = sanitize.FilterString(f.ExceptDescription)
	}

	f.MatchReleaseGroups = sanitize.FilterString(f.MatchReleaseGroups)
	f.ExceptReleaseGroups = sanitize.FilterString(f.ExceptReleaseGroups)

	f.MatchCategories = sanitize.FilterString(f.MatchCategories)
	f.ExceptCategories = sanitize.FilterString(f.ExceptCategories)

	f.MatchUploaders = sanitize.FilterString(f.MatchUploaders)
	f.ExceptUploaders = sanitize.FilterString(f.ExceptUploaders)

	f.Tags = sanitize.FilterString(f.Tags)
	f.TagsAny = sanitize.FilterString(f.TagsAny)
	f.ExceptTags = sanitize.FilterString(f.ExceptTags)

	if !f.UseRegexReleaseTags {
		f.MatchReleaseTags = sanitize.FilterString(f.MatchReleaseTags)
		f.ExceptReleaseTags = sanitize.FilterString(f.ExceptReleaseTags)
	}

	f.Years = sanitize.FilterString(f.Years)
	f.Months = sanitize.FilterString(f.Months)
	f.Days = sanitize.FilterString(f.Days)

	f.Artists = sanitize.FilterString(f.Artists)
	f.Albums = sanitize.FilterString(f.Albums)

	f.MatchRecordLabels = sanitize.FilterString(f.MatchRecordLabels)
	f.ExceptRecordLabels = sanitize.FilterString(f.ExceptRecordLabels)

	return nil
}

func (f *Filter) CheckFilter(r *Release) (*RejectionReasons, bool) {
	f.RejectReasons = NewRejectionReasons()

	// The release is reused across filters, so checks requested by a previous filter must not carry over.
	r.AdditionalSizeCheckRequired = false
	r.AdditionalUploaderCheckRequired = false
	r.AdditionalRecordLabelCheckRequired = false

	// Max downloads check. If reached return early so other filters can be checked as quick as possible.
	if f.IsMaxDownloadsLimitEnabled() && !f.checkMaxDownloads() {
		msg := fmt.Sprintf("reached %d per %s", f.MaxDownloads, f.MaxDownloadsUnit)
		if period := f.MaxDownloadsPeriodNormalized(); period > 1 {
			msg = fmt.Sprintf("reached %d per %d %s", f.MaxDownloads, period, f.MaxDownloadsUnit)
		}

		f.RejectReasons.Addf("max downloads", "[%[1]s] %[3]s", f.Downloads.String(), msg)
		return f.RejectReasons, false
	}

	if len(f.Bonus) > 0 && !sliceContainsSlice(r.Bonus, f.Bonus) {
		f.RejectReasons.Add("bonus", r.Bonus, f.Bonus)
	}

	if f.Freeleech && r.Freeleech != f.Freeleech {
		f.RejectReasons.Add("freeleech", r.Freeleech, f.Freeleech)
	}

	if f.FreeleechPercent != "" && !checkFreeleechPercent(r.FreeleechPercent, f.FreeleechPercent) {
		f.RejectReasons.Add("freeleech percent", r.FreeleechPercent, f.FreeleechPercent)
	}

	if len(f.AnnounceTypes) > 0 && !basicContainsSlice(string(r.AnnounceType), f.AnnounceTypes) {
		f.RejectReasons.Add("match announce type", r.AnnounceType, f.AnnounceTypes)
	}

	if len(f.Origins) > 0 && !containsSlice(r.Origin, f.Origins) {
		f.RejectReasons.Add("match origin", r.Origin, f.Origins)
	}
	if len(f.ExceptOrigins) > 0 && containsSlice(r.Origin, f.ExceptOrigins) {
		f.RejectReasons.Add("except origin", r.Origin, f.ExceptOrigins)
	}

	// title is the parsed title
	if f.Shows != "" && !contains(r.Title, f.Shows) {
		f.RejectReasons.Add("shows", r.Title, f.Shows)
	}

	if f.Seasons != "" && !containsIntStrings(r.Season, f.Seasons) {
		f.RejectReasons.Add("season", r.Season, f.Seasons)
	}

	if f.Episodes != "" && !containsIntStrings(r.Episode, f.Episodes) {
		f.RejectReasons.Add("episodes", r.Episode, f.Episodes)
	}

	// matchRelease
	// match against regex
	if f.UseRegex {
		if f.MatchReleases != "" && !matchRegex(r.TorrentName, f.MatchReleases) {
			f.RejectReasons.Add("match releases: REGEX", r.TorrentName, f.MatchReleases)
		}

		if f.ExceptReleases != "" && matchRegex(r.TorrentName, f.ExceptReleases) {
			f.RejectReasons.Add("except releases: REGEX", r.TorrentName, f.ExceptReleases)
		}

	} else {
		if f.MatchReleases != "" && !containsFuzzy(r.TorrentName, f.MatchReleases) {
			f.RejectReasons.Add("match releases", r.TorrentName, f.MatchReleases)
		}

		if f.ExceptReleases != "" && containsFuzzy(r.TorrentName, f.ExceptReleases) {
			f.RejectReasons.Add("except releases", r.TorrentName, f.ExceptReleases)
		}
	}

	if f.MatchReleaseGroups != "" && !contains(r.Group, f.MatchReleaseGroups) {
		f.RejectReasons.Add("match release groups", r.Group, f.MatchReleaseGroups)
	}

	if f.ExceptReleaseGroups != "" && contains(r.Group, f.ExceptReleaseGroups) {
		f.RejectReasons.Add("except release groups", r.Group, f.ExceptReleaseGroups)
	}

	// check raw releaseTags string
	if f.UseRegexReleaseTags {
		if f.MatchReleaseTags != "" && !matchRegex(r.ReleaseTags, f.MatchReleaseTags) {
			f.RejectReasons.Add("match release tags: REGEX", r.ReleaseTags, f.MatchReleaseTags)
		}

		if f.ExceptReleaseTags != "" && matchRegex(r.ReleaseTags, f.ExceptReleaseTags) {
			f.RejectReasons.Add("except release tags: REGEX", r.ReleaseTags, f.ExceptReleaseTags)
		}

	} else {
		if f.MatchReleaseTags != "" && !containsFuzzy(r.ReleaseTags, f.MatchReleaseTags) {
			f.RejectReasons.Add("match release tags", r.ReleaseTags, f.MatchReleaseTags)
		}

		if f.ExceptReleaseTags != "" && containsFuzzy(r.ReleaseTags, f.ExceptReleaseTags) {
			f.RejectReasons.Add("except release tags", r.ReleaseTags, f.ExceptReleaseTags)
		}
	}

	if (f.MatchUploaders != "" || f.ExceptUploaders != "") && !f.checkUploader(r) {
		// f.checkUploader sets the rejections
	}

	if (f.MatchRecordLabels != "" || f.ExceptRecordLabels != "") && !f.checkRecordLabel(r) {
		// f.checkRecordLabel sets the rejections
	}

	if len(f.MatchLanguage) > 0 && !sliceContainsSlice(r.Language, f.MatchLanguage) {
		f.RejectReasons.Add("match language", r.Language, f.MatchLanguage)
	}

	if len(f.ExceptLanguage) > 0 && sliceContainsSlice(r.Language, f.ExceptLanguage) {
		f.RejectReasons.Add("except language", r.Language, f.ExceptLanguage)
	}

	if len(f.Resolutions) > 0 && !containsSlice(r.Resolution, f.Resolutions) {
		f.RejectReasons.Add("resolution", r.Resolution, f.Resolutions)
	}

	if len(f.Codecs) > 0 && !sliceContainsSlice(r.Codec, f.Codecs) {
		f.RejectReasons.Add("codec", r.Codec, f.Codecs)
	}

	if len(f.Sources) > 0 && !containsSlice(r.Source, f.Sources) {
		f.RejectReasons.Add("source", r.Source, f.Sources)
	}

	if len(f.Containers) > 0 && !containsSlice(r.Container, f.Containers) {
		f.RejectReasons.Add("container", r.Container, f.Containers)
	}

	if len(f.MatchHDR) > 0 && !matchHDR(r.HDR, f.MatchHDR) {
		f.RejectReasons.Add("match hdr", strings.Join(r.HDR, " "), f.MatchHDR)
	}

	if len(f.ExceptHDR) > 0 && matchHDR(r.HDR, f.ExceptHDR) {
		f.RejectReasons.Add("except hdr", strings.Join(r.HDR, " "), f.ExceptHDR)
	}

	// Other is parsed into the Other slice from rls
	if len(f.MatchOther) > 0 && !sliceContainsSlice(r.Other, f.MatchOther) {
		f.RejectReasons.Add("match other", r.Other, f.MatchOther)
	}

	// Other is parsed into the Other slice from rls
	if len(f.ExceptOther) > 0 && sliceContainsSlice(r.Other, f.ExceptOther) {
		f.RejectReasons.Add("except other", r.Other, f.ExceptOther)
	}

	if f.Years != "" && !containsIntStrings(r.Year, f.Years) {
		f.RejectReasons.Add("year", r.Year, f.Years)
	}

	if f.Months != "" && !containsIntStrings(r.Month, f.Months) {
		f.RejectReasons.Add("month", r.Month, f.Months)
	}

	if f.Days != "" && !containsIntStrings(r.Day, f.Days) {
		f.RejectReasons.Add("day", r.Day, f.Days)
	}

	if f.MatchCategories != "" {
		var categories []string
		categories = append(categories, r.Categories...)
		if r.Category != "" {
			categories = append(categories, r.Category)
		}
		if !contains(r.Category, f.MatchCategories) && !containsAny(categories, f.MatchCategories) {
			f.RejectReasons.Add("match category", strings.Join(categories, ","), f.MatchCategories)
		}
	}

	if f.ExceptCategories != "" {
		var categories []string
		categories = append(categories, r.Categories...)
		if r.Category != "" {
			categories = append(categories, r.Category)
		}
		if containsAny(categories, f.ExceptCategories) {
			f.RejectReasons.Add("except category", strings.Join(categories, ","), f.ExceptCategories)
		}
	}

	// music related
	if len(f.MatchReleaseTypes) > 0 && !containsSlice(r.Category, f.MatchReleaseTypes) {
		f.RejectReasons.Add("release type", r.Category, f.MatchReleaseTypes)
	}

	if f.MinSize != "" && !f.checkSizeFilter(r) {
		f.RejectReasons.Add("min size", r.Size, f.MinSize)
	}

	if f.MaxSize != "" && !f.checkSizeFilter(r) {
		f.RejectReasons.Add("max size", r.Size, f.MaxSize)
	}

	if f.Tags != "" {
		if f.TagsMatchLogic == "ALL" && !containsAll(r.Tags, f.Tags) {
			f.RejectReasons.Add("match tags: ALL", r.Tags, f.Tags)
		} else if !containsAny(r.Tags, f.Tags) { // TagsMatchLogic is set to "" by default, this makes sure that "" and "ANY" are treated the same way.
			f.RejectReasons.Add("match tags: ANY", r.Tags, f.Tags)
		}
	}

	if f.ExceptTags != "" {
		if f.ExceptTagsMatchLogic == "ALL" {
			if containsAll(r.Tags, f.ExceptTags) {
				f.RejectReasons.Add("except tags: ALL", r.Tags, f.ExceptTags)
			}
		} else if containsAny(r.Tags, f.ExceptTags) { // ExceptTagsMatchLogic is set to "" by default, this makes sure that "" and "ANY" are treated the same way.
			f.RejectReasons.Add("except tags: ANY", r.Tags, f.ExceptTags)
		}
	}

	if len(f.Artists) > 0 && !contains(r.Artists, f.Artists) {
		f.RejectReasons.Add("artists", r.Artists, f.Artists)
	}

	if len(f.Albums) > 0 && !contains(r.Title, f.Albums) {
		f.RejectReasons.Add("albums", r.Title, f.Albums)
	}

	// Perfect flac: FLAC and either CD with 100% log score,
	// or any non-CD media where log/cue don't apply (RED/OPS definition)
	if f.PerfectFlac {
		if rejections, ok := f.IsPerfectFLAC(r); !ok {
			f.RejectReasons.Add("perfect flac",
				fmt.Sprintf("%s %s %s (log: %t, score: %d)", r.Source, r.AudioFormat, r.Bitrate, r.HasLog, r.LogScore),
				strings.Join(rejections, ", "),
			)
		}
	}

	if len(f.Formats) > 0 && !sliceContainsSlice(r.Audio, f.Formats) {
		f.RejectReasons.Add("formats", r.Audio, f.Formats)
	}

	if len(f.Quality) > 0 && !containsMatchBasic(r.Audio, f.Quality) {
		f.RejectReasons.Add("quality", r.Audio, f.Quality)
	}

	if len(f.Media) > 0 && !containsSlice(r.Source, f.Media) {
		f.RejectReasons.Add("media", r.Source, f.Media)
	}

	if f.Cue && !containsAny(r.Audio, "Cue") {
		f.RejectReasons.Add("cue", r.Audio, "Cue")
	}

	if f.Log && !containsAny(r.Audio, "Log") {
		f.RejectReasons.Add("log", r.Audio, "Log")
	}

	if f.Log && f.LogScore != 0 && r.LogScore != f.LogScore {
		f.RejectReasons.Add("log score", r.LogScore, f.LogScore)
	}

	// check description string
	if f.UseRegexDescription {
		if f.MatchDescription != "" && !matchRegex(r.Description, f.MatchDescription) {
			f.RejectReasons.Add("match description: REGEX", r.Description, f.MatchDescription)
		}

		if f.ExceptDescription != "" && matchRegex(r.Description, f.ExceptDescription) {
			f.RejectReasons.Add("except description: REGEX", r.Description, f.ExceptDescription)
		}

	} else {
		if f.MatchDescription != "" && !containsFuzzy(r.Description, f.MatchDescription) {
			f.RejectReasons.Add("match description", r.Description, f.MatchDescription)
		}

		if f.ExceptDescription != "" && containsFuzzy(r.Description, f.ExceptDescription) {
			f.RejectReasons.Add("except description", r.Description, f.ExceptDescription)
		}
	}

	// Min and Max Seeders/Leechers is only for Torznab feeds
	if f.MinSeeders > 0 {
		if f.MinSeeders > r.Seeders {
			f.RejectReasons.Add("min seeders", r.Seeders, f.MinSeeders)
		}
	}

	if f.MaxSeeders > 0 {
		if f.MaxSeeders < r.Seeders {
			f.RejectReasons.Add("max seeders", r.Seeders, f.MaxSeeders)
		}
	}

	if f.MinLeechers > 0 {
		if f.MinLeechers > r.Leechers {
			f.RejectReasons.Add("min leechers", r.Leechers, f.MinLeechers)
		}
	}

	if f.MaxLeechers > 0 {
		if f.MaxLeechers < r.Leechers {
			f.RejectReasons.Add("max leechers", r.Leechers, f.MaxLeechers)
		}
	}

	if f.RejectReasons.Len() > 0 {
		return f.RejectReasons, false
	}

	return f.RejectReasons, true
}

// IsMaxDownloadsLimitEnabled if max downloads is greater than 0 and a unit is set return true
func (f *Filter) IsMaxDownloadsLimitEnabled() bool {
	return f.MaxDownloads > 0 && f.MaxDownloadsUnit != ""
}

func (f *Filter) checkMaxDownloads() bool {
	if f.Downloads == nil {
		return false
	}

	return f.Downloads.PeriodCount < f.MaxDownloads
}

// checkSizeFilter compares the filter size limits to a release's size if it is
// known from the announce line.
func (f *Filter) checkSizeFilter(r *Release) bool {
	if r.Size == 0 {
		r.AdditionalSizeCheckRequired = true
		return true
	} else {
		r.AdditionalSizeCheckRequired = false
	}

	sizeOK, err := f.CheckReleaseSize(r.Size)
	if err != nil {
		f.RejectReasons.Add("size: ERROR", fmt.Sprintf("error checking release size against filter: %v", err), f.MinSize)
		return false
	}

	if !sizeOK {
		return false
	}

	return true
}

// checkUploader checks if the uploader is within the given list.
// if the haystack is not empty but the uploader is, then a further
// investigation is needed
func (f *Filter) checkUploader(r *Release) bool {
	if r.Uploader == "" && (r.Indexer.Identifier == "redacted" || r.Indexer.Identifier == "ops" || r.Indexer.Identifier == "crumbs") {
		r.AdditionalUploaderCheckRequired = true
		return true
	}

	if f.MatchUploaders != "" && !contains(r.Uploader, f.MatchUploaders) {
		f.RejectReasons.Add("match uploaders", r.Uploader, f.MatchUploaders)
	}

	if f.ExceptUploaders != "" && contains(r.Uploader, f.ExceptUploaders) {
		f.RejectReasons.Add("except uploaders", r.Uploader, f.ExceptUploaders)
	}

	return true
}

// checkRecordLabel checks if the record label is within the given list.
// if the haystack is not empty but the record label is, then a further
// investigation is needed
func (f *Filter) checkRecordLabel(r *Release) bool {
	if r.RecordLabel == "" && (r.Indexer.Identifier == "redacted" || r.Indexer.Identifier == "ops" || r.Indexer.Identifier == "crumbs") {
		r.AdditionalRecordLabelCheckRequired = true
		return true
	}

	if f.MatchRecordLabels != "" && !contains(r.RecordLabel, f.MatchRecordLabels) {
		f.RejectReasons.Add("match record labels", r.RecordLabel, f.MatchRecordLabels)
	}

	if f.ExceptRecordLabels != "" && contains(r.RecordLabel, f.ExceptRecordLabels) {
		f.RejectReasons.Add("except record labels", r.RecordLabel, f.ExceptRecordLabels)
	}

	return true
}

// IsPerfectFLAC matches the RED/OPS definition of a Perfect FLAC:
// FLAC and either a CD rip with a 100% log score, or a rip from any
// non-CD media (Vinyl/WEB/DVD/Soundboard/Cassette/SACD/Blu-ray/DAT),
// where log/cue do not apply.
func (f *Filter) IsPerfectFLAC(r *Release) ([]string, bool) {
	rejections := []string{}

	if r.AudioFormat != "FLAC" {
		rejections = append(rejections, fmt.Sprintf("wanted Format FLAC, got %s", r.AudioFormat))
	}

	if !containsSlice(r.Bitrate, []string{"Lossless", "24bit Lossless"}) {
		rejections = append(rejections, fmt.Sprintf("wanted Bitrate Lossless / 24bit Lossless, got %s", r.Bitrate))
	}

	switch {
	case containsSlice(r.Source, []string{"CD"}):
		if !r.HasLog {
			rejections = append(rejections, fmt.Sprintf("wanted Log, got %t", r.HasLog))
		}
		if r.LogScore != 100 {
			rejections = append(rejections, fmt.Sprintf("wanted Log Score 100, got %d", r.LogScore))
		}

	case containsSlice(r.Source, []string{"Vinyl", "WEB", "DVD", "Soundboard", "Cassette", "SACD", "Blu-Ray", "Blu-ray", "BD", "DAT"}):
		// perfect by definition for FLAC; log/cue don't apply to non-CD media

	default:
		rejections = append(rejections, fmt.Sprintf("wanted Source CD (100%% log) or Vinyl/WEB/DVD/Soundboard/Cassette/SACD/Blu-ray/DAT, got %s", r.Source))
	}

	return rejections, len(rejections) == 0
}

func matchRegex(tag string, filterList string) bool {
	if tag == "" {
		return false
	}

	sp, err := splitter.NewSplitter(',',
		splitter.DoubleQuotes,
		splitter.Parenthesis,
		splitter.CurlyBrackets,
		splitter.SquareBrackets,
	)

	if err != nil {
		return false
	}

	filters, err := sp.Split(filterList)
	if err != nil {
		return false
	}

	for _, filter := range filters {
		if filter == "" {
			continue
		}
		re, err := regexcache.Compile(`(?i)(?:` + filter + `)`)
		if err != nil {
			return false
		}
		match := re.MatchString(tag)
		if match {
			return true
		}
	}

	return false
}

// checkFilterIntStrings "1,2,3-20"
func containsIntStrings(value int, filterList string) bool {
	for filter := range strings.SplitSeq(filterList, ",") {
		filter = strings.Replace(filter, "%", "", -1)
		filter = strings.TrimSpace(filter)

		if strings.Contains(filter, "-") {
			minMax := strings.Split(filter, "-")

			if len(minMax) == 2 {
				// to int
				minValue, err := strconv.ParseInt(strings.TrimSpace(minMax[0]), 10, 32)
				if err != nil {
					return false
				}

				maxValue, err := strconv.ParseInt(strings.TrimSpace(minMax[1]), 10, 32)
				if err != nil {
					return false
				}

				if minValue > maxValue {
					// handle error
					return false
				}

				// if announcePercent is greater than minValue and less than maxValue return true
				if value >= int(minValue) && value <= int(maxValue) {
					return true
				}
			}

			// continue to next filter if there is one, otherwise the parseInt will fail when it's a year range
			continue
		}

		filterInt, err := strconv.ParseInt(filter, 10, 32)
		if err != nil {
			return false
		}

		if int(filterInt) == value {
			return true
		}
	}

	return false
}

type StringValue string

func (v StringValue) Check(arg string) bool {
	return v != "" && !contains(arg, string(v))
}

func contains(tag string, filter string) bool {
	return containsMatch([]string{tag}, strings.Split(filter, ","))
}

func containsFuzzy(tag string, filter string) bool {
	return containsMatchFuzzy([]string{tag}, strings.Split(filter, ","))
}

func containsSlice(tag string, filters []string) bool {
	return containsMatch([]string{tag}, filters)
}

func containsAny(tags []string, filter string) bool {
	return containsMatch(tags, strings.Split(filter, ","))
}

func containsAll(tags []string, filter string) bool {
	return containsAllMatch(tags, strings.Split(filter, ","))
}

func containsAnyOther(filter string, tags ...string) bool {
	return containsMatch(tags, strings.Split(filter, ","))
}

func sliceContainsSlice(tags []string, filters []string) bool {
	return containsMatchBasic(tags, filters)
}

func containsMatchFuzzy(tags []string, filters []string) bool {
	advanced := make([]string, 0, len(filters))
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tag = strings.ToLower(tag)

		clear(advanced)
		for _, filter := range filters {
			if filter == "" {
				continue
			}

			filter = strings.TrimSpace(filter)
			filter = strings.ToLower(filter)

			// check if line contains * or ?, if so try wildcard match, otherwise try substring match
			a := strings.ContainsAny(filter, "?|*")
			if a {
				advanced = append(advanced, filter)
			} else if strings.Contains(tag, filter) {
				return true
			}
		}

		if wildcard.MatchSlice(advanced, tag) {
			return true
		}
	}

	return false
}

func containsMatch(tags []string, filters []string) bool {
	advanced := make([]string, 0, len(filters))
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tag = strings.ToLower(tag)

		clear(advanced)
		for _, filter := range filters {
			if filter == "" {
				continue
			}

			filter = strings.TrimSpace(filter)
			filter = strings.ToLower(filter)

			// check if line contains * or ?, if so try wildcard match, otherwise try substring match
			a := strings.ContainsAny(filter, "?|*")
			if a {
				advanced = append(advanced, filter)
			} else if tag == filter {
				return true
			}
		}

		if wildcard.MatchSlice(advanced, tag) {
			return true
		}
	}

	return false
}

func containsAllMatch(tags []string, filters []string) bool {
	for _, filter := range filters {
		if filter == "" {
			continue
		}

		filter = strings.TrimSpace(filter)
		filter = strings.ToLower(filter)

		found := false

		wildFilter := strings.ContainsAny(filter, "?|*")

		for _, tag := range tags {
			if tag == "" {
				continue
			}

			tag = strings.ToLower(tag)

			if tag == filter {
				found = true
				break
			} else if wildFilter {
				if wildcard.Match(filter, tag) {
					found = true
					break
				}
			}
		}

		if !found {
			return false
		}
	}

	return true
}

func containsMatchBasic(tags []string, filters []string) bool {
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tag = strings.ToLower(tag)

		for _, filter := range filters {
			if filter == "" {
				continue
			}

			filter = strings.TrimSpace(filter)
			filter = strings.ToLower(filter)

			if tag == filter {
				return true
			}
		}
	}

	return false
}

func containsAnySlice(tags []string, filters []string) bool {
	advanced := make([]string, 0, len(filters))
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		tag = strings.ToLower(tag)

		clear(advanced)
		for _, filter := range filters {
			if filter == "" {
				continue
			}

			filter = strings.TrimSpace(filter)
			filter = strings.ToLower(filter)

			// check if line contains * or ?, if so try wildcard match, otherwise try substring match
			a := strings.ContainsAny(filter, "?|*")
			if a {
				advanced = append(advanced, filter)
			} else if tag == filter {
				return true
			}
		}

		if wildcard.MatchSlice(advanced, tag) {
			return true
		}
	}

	return false
}

func basicContainsSlice(tag string, filters []string) bool {
	return basicContainsMatch([]string{tag}, filters)
}

func basicContainsMatch(tags []string, filters []string) bool {
	for _, tag := range tags {
		if tag == "" {
			continue
		}

		for _, filter := range filters {
			if filter == "" {
				continue
			}

			if tag == filter {
				return true
			}
		}
	}

	return false
}

func checkFreeleechPercent(announcePercent int, filterPercent string) bool {
	for filter := range strings.SplitSeq(filterPercent, ",") {
		filter = strings.Replace(filter, "%", "", -1)
		filter = strings.TrimSpace(filter)

		if strings.Contains(filter, "-") {
			minMax := strings.Split(filter, "-")

			if len(minMax) == 2 {
				// to int
				minValue, err := strconv.ParseInt(strings.TrimSpace(minMax[0]), 10, 32)
				if err != nil {
					return false
				}

				maxValue, err := strconv.ParseInt(strings.TrimSpace(minMax[1]), 10, 32)
				if err != nil {
					return false
				}

				if minValue > maxValue {
					// handle error
					return false
				} else {
					// if announcePercent is greater than minValue and less than maxValue return true
					if announcePercent >= int(minValue) && announcePercent <= int(maxValue) {
						return true
					}
				}

				continue
			}
		}

		filterPercentInt, err := strconv.ParseInt(filter, 10, 32)
		if err != nil {
			return false
		}

		if int(filterPercentInt) == announcePercent {
			return true
		}
	}

	return false
}

func matchHDR(releaseValues []string, filterValues []string) bool {
	for _, filter := range filterValues {
		if filter == "" {
			continue
		}

		filter = strings.TrimSpace(filter)
		filter = strings.ToLower(filter)

		// for filter with dual tag like "DV HDR"
		parts := strings.Split(filter, " ")
		if len(parts) == 2 {
			partsMatched := 0
			for _, part := range parts {
				for _, tag := range releaseValues {
					if tag == "" {
						continue
					}
					tag = strings.ToLower(tag)
					if tag == part {
						partsMatched++
					}
					if len(parts) == partsMatched {
						return true
					}
				}
			}
		} else {
			matches := 0
			if len(releaseValues) == 2 {
				for _, tag := range releaseValues {
					if tag == "" {
						continue
					}
					tag = strings.ToLower(tag)
					if tag == filter {
						matches++
					}
				}

				if matches == len(releaseValues) {
					return true
				}
			} else {
				for _, tag := range releaseValues {
					if tag == "" {
						continue
					}
					tag = strings.ToLower(tag)
					if tag == filter {
						return true
					}
				}
			}
		}
	}

	return false
}

func (f *Filter) CheckReleaseSize(releaseSize uint64) (bool, error) {
	minBytes, maxBytes, err := f.parsedSizeLimits()
	if err != nil {
		return false, err
	}

	if minBytes != nil && releaseSize <= *minBytes {
		f.RejectReasons.Addf("release size", "release size %[2]d bytes is smaller than filter min size %[3]d bytes", releaseSize, *minBytes)
		return false, nil
	}

	if maxBytes != nil && releaseSize >= *maxBytes {
		f.RejectReasons.Addf("release size", "release size %[2]d bytes is larger than filter max size %[3]d bytes", releaseSize, *maxBytes)
		return false, nil
	}

	return true, nil
}

func (f *Filter) CheckUploader(uploader string) (bool, error) {
	if f.MatchUploaders != "" && !contains(uploader, f.MatchUploaders) {
		f.RejectReasons.Add("match uploader", uploader, f.MatchUploaders)
		return false, nil
	}

	if f.ExceptUploaders != "" && contains(uploader, f.ExceptUploaders) {
		f.RejectReasons.Add("except uploader", uploader, f.ExceptUploaders)
		return false, nil
	}

	return true, nil
}

func (f *Filter) CheckRecordLabel(recordLabel string) (bool, error) {
	if f.MatchRecordLabels != "" && !contains(recordLabel, f.MatchRecordLabels) {
		f.RejectReasons.Add("match record label", recordLabel, f.MatchRecordLabels)
		return false, nil
	}

	if f.ExceptRecordLabels != "" && contains(recordLabel, f.ExceptRecordLabels) {
		f.RejectReasons.Add("except record label", recordLabel, f.ExceptRecordLabels)
		return false, nil
	}

	return true, nil
}

// parsedSizeLimits parses filter bytes limits (expressed as a string) into a
// uint64 number of bytes. The bounds are returned as *uint64 number of bytes,
// with "nil" representing "no limit". We break out filter size limit parsing
// into a discrete step so that we can more easily check parsability at filter
// creation time.
func (f *Filter) parsedSizeLimits() (*uint64, *uint64, error) {
	minBytes, err := parseBytes(f.MinSize)
	if err != nil {
		return nil, nil, errors.Wrap(err, "could not parse filter min size")
	}

	maxBytes, err := parseBytes(f.MaxSize)
	if err != nil {
		return nil, nil, errors.Wrap(err, "could not parse filter max size")
	}

	return minBytes, maxBytes, nil
}

// parseBytes parses a string representation of a file size into a number of
// bytes. It returns a *uint64 where "nil" represents "none" (corresponding to
// the empty string)
func parseBytes(s string) (*uint64, error) {
	if s == "" {
		return nil, nil
	}
	b, err := humanize.ParseBytes(s)
	return &b, err
}
