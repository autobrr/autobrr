// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/lib/pq"
	"github.com/rs/zerolog"
)

type FeedRepo struct {
	log zerolog.Logger
	db  *DB
}

func NewFeedRepo(log zerolog.Logger, db *DB) *FeedRepo {
	return &FeedRepo{
		log: log.With().Str("repo", "feed").Logger(),
		db:  db,
	}
}

func (r *FeedRepo) FindOne(ctx context.Context, params domain.FindOneParams) (*domain.Feed, error) {
	queryBuilder := r.db.squirrel.
		Select(
			"f.id",
			"i.id",
			"i.identifier",
			"i.identifier_external",
			"i.name",
			"i.use_proxy",
			"i.proxy_id",
			"i.enabled",
			"f.name",
			"f.type",
			"f.enabled",
			"f.url",
			"f.interval",
			"f.timeout",
			"f.max_age",
			"f.categories",
			"f.capabilities",
			"f.api_key",
			"f.cookie",
			"f.user_agent",
			"f.tls_skip_verify",
			"f.last_run",
			"f.settings",
			"f.created_at",
			"f.updated_at",
			"f.indexer_id",
		).
		From("feed f").
		LeftJoin("indexer i ON f.indexer_id = i.id")

	if params.FeedID != 0 {
		queryBuilder = queryBuilder.Where(sq.Eq{"f.id": params.FeedID})
	} else if params.IndexerID != 0 {
		queryBuilder = queryBuilder.Where(sq.Eq{"f.indexer_id": params.IndexerID})
	} else if params.IndexerIdentifier != "" {
		queryBuilder = queryBuilder.Where(sq.Eq{"i.identifier": params.IndexerIdentifier})
	} else {
		return nil, errors.New("invalid params")
	}

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	row := r.db.Handler.QueryRowContext(ctx, query, args...)
	if err := row.Err(); err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}

	var f domain.Feed

	var apiKey, cookie, userAgent, settings sql.NullString
	var indexerID, indexerProxyID sql.NullInt64
	var indexerIdentifier, indexerIdentifierExternal, indexerName sql.NullString
	var lastRun sql.NullTime
	var capabilitiesJSONString sql.NullString
	var indexerUseProxy, indexerEnabled sql.NullBool
	var categoriesText []string

	if err := row.Scan(&f.ID, &indexerID, &indexerIdentifier, &indexerIdentifierExternal, &indexerName, &indexerUseProxy, &indexerProxyID, &indexerEnabled, &f.Name, &f.Type, &f.Enabled, &f.URL, &f.Interval, &f.Timeout, &f.MaxAge, pq.Array(&categoriesText), &capabilitiesJSONString, &apiKey, &cookie, &userAgent, &f.TLSSkipVerify, &lastRun, &settings, &f.CreatedAt, &f.UpdatedAt, &f.IndexerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrRecordNotFound
		}

		return nil, errors.Wrap(err, "error scanning row")
	}

	if len(categoriesText) > 0 {
		categories, err := parseCategoryIDs(categoriesText)
		if err != nil {
			return nil, err
		}
		f.Categories = categories
	}

	if indexerID.Valid {
		f.Indexer.ID = int(indexerID.Int64)
		f.Indexer.Identifier = indexerIdentifier.String
		f.Indexer.IdentifierExternal = indexerIdentifierExternal.String
		f.Indexer.Name = indexerName.String
		f.UseProxy = indexerUseProxy.Bool
		f.ProxyID = indexerProxyID.Int64
		f.IndexerEnabled = indexerEnabled.Bool
	}

	f.LastRun = lastRun.Time
	f.ApiKey = apiKey.String
	f.Cookie = cookie.String
	f.UserAgent = userAgent.String

	if settings.Valid {
		var settingsJson domain.FeedSettingsJSON
		if err = json.Unmarshal([]byte(settings.String), &settingsJson); err != nil {
			return nil, errors.Wrap(err, "error unmarshal settings")
		}

		f.Settings = &settingsJson
	}

	if capabilitiesJSONString.Valid {
		var capabilitiesJson domain.FeedCapabilities
		if err = json.Unmarshal([]byte(capabilitiesJSONString.String), &capabilitiesJson); err != nil {
			return nil, errors.Wrap(err, "error unmarshal capabilities")
		}

		f.Capabilities = &capabilitiesJson
	}

	return &f, nil
}

func (r *FeedRepo) FindByID(ctx context.Context, id int) (*domain.Feed, error) {
	queryBuilder := r.db.squirrel.
		Select(
			"f.id",
			"i.id",
			"i.identifier",
			"i.identifier_external",
			"i.name",
			"i.use_proxy",
			"i.proxy_id",
			"i.enabled",
			"f.name",
			"f.type",
			"f.enabled",
			"f.url",
			"f.interval",
			"f.timeout",
			"f.max_age",
			"f.categories",
			"f.capabilities",
			"f.api_key",
			"f.cookie",
			"f.user_agent",
			"f.tls_skip_verify",
			"f.last_run",
			"f.settings",
			"f.created_at",
			"f.updated_at",
		).
		From("feed f").
		Join("indexer i ON f.indexer_id = i.id").
		Where(sq.Eq{"f.id": id})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	row := r.db.Handler.QueryRowContext(ctx, query, args...)
	if err := row.Err(); err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}

	var f domain.Feed

	var apiKey, cookie, userAgent, settings sql.NullString
	var proxyID sql.NullInt64
	var lastRun sql.NullTime
	var capabilitiesJSONString sql.NullString
	var indexerEnabled sql.NullBool
	var categoriesText []string

	if err := row.Scan(&f.ID, &f.Indexer.ID, &f.Indexer.Identifier, &f.Indexer.IdentifierExternal, &f.Indexer.Name, &f.UseProxy, &proxyID, &indexerEnabled, &f.Name, &f.Type, &f.Enabled, &f.URL, &f.Interval, &f.Timeout, &f.MaxAge, pq.Array(&categoriesText), &capabilitiesJSONString, &apiKey, &cookie, &userAgent, &f.TLSSkipVerify, &lastRun, &settings, &f.CreatedAt, &f.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrRecordNotFound
		}

		return nil, errors.Wrap(err, "error scanning row")
	}

	if len(categoriesText) > 0 {
		categories, err := parseCategoryIDs(categoriesText)
		if err != nil {
			return nil, err
		}
		f.Categories = categories
	}

	f.ProxyID = proxyID.Int64
	f.IndexerEnabled = indexerEnabled.Bool
	f.LastRun = lastRun.Time
	f.ApiKey = apiKey.String
	f.Cookie = cookie.String
	f.UserAgent = userAgent.String

	if settings.Valid {
		var settingsJson domain.FeedSettingsJSON
		if err = json.Unmarshal([]byte(settings.String), &settingsJson); err != nil {
			return nil, errors.Wrap(err, "error unmarshal settings")
		}

		f.Settings = &settingsJson
	}

	if capabilitiesJSONString.Valid {
		var capabilitiesJson domain.FeedCapabilities
		if err = json.Unmarshal([]byte(capabilitiesJSONString.String), &capabilitiesJson); err != nil {
			return nil, errors.Wrap(err, "error unmarshal capabilities")
		}
		f.Capabilities = &capabilitiesJson
	}

	return &f, nil
}

func (r *FeedRepo) Find(ctx context.Context) ([]domain.Feed, error) {
	queryBuilder := r.db.squirrel.
		Select(
			"f.id",
			"i.id",
			"i.identifier",
			"i.identifier_external",
			"i.name",
			"i.use_proxy",
			"i.proxy_id",
			"i.enabled",
			"f.name",
			"f.type",
			"f.enabled",
			"f.url",
			"f.interval",
			"f.timeout",
			"f.max_age",
			"f.categories",
			"f.capabilities",
			"f.api_key",
			"f.cookie",
			"f.user_agent",
			"f.tls_skip_verify",
			"f.last_run",
			"f.settings",
			"f.created_at",
			"f.updated_at",
		).
		From("feed f").
		Join("indexer i ON f.indexer_id = i.id").
		OrderBy("f.name ASC")

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	rows, err := r.db.Handler.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}

	defer rows.Close()

	feeds := make([]domain.Feed, 0)
	for rows.Next() {
		var f domain.Feed

		var apiKey, cookie, userAgent, settings sql.NullString
		var lastRun sql.NullTime
		var capabilitiesJSONString sql.NullString
		var proxyID sql.NullInt64
		var indexerEnabled sql.NullBool
		var categoriesText []string

		if err := rows.Scan(&f.ID, &f.Indexer.ID, &f.Indexer.Identifier, &f.Indexer.IdentifierExternal, &f.Indexer.Name, &f.UseProxy, &proxyID, &indexerEnabled, &f.Name, &f.Type, &f.Enabled, &f.URL, &f.Interval, &f.Timeout, &f.MaxAge, pq.Array(&categoriesText), &capabilitiesJSONString, &apiKey, &cookie, &userAgent, &f.TLSSkipVerify, &lastRun, &settings, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, errors.Wrap(err, "error scanning row")
		}

		if len(categoriesText) > 0 {
			categories, err := parseCategoryIDs(categoriesText)
			if err != nil {
				return nil, err
			}
			f.Categories = categories
		}

		f.ProxyID = proxyID.Int64
		f.IndexerEnabled = indexerEnabled.Bool
		f.LastRun = lastRun.Time
		f.ApiKey = apiKey.String
		f.Cookie = cookie.String
		f.UserAgent = userAgent.String

		f.Settings = &domain.FeedSettingsJSON{
			DownloadType: domain.FeedDownloadTypeTorrent,
		}

		if settings.Valid {
			var settingsJson domain.FeedSettingsJSON
			if err = json.Unmarshal([]byte(settings.String), &settingsJson); err != nil {
				return nil, errors.Wrap(err, "error unmarshal settings")
			}

			f.Settings = &settingsJson
		}

		if capabilitiesJSONString.Valid {
			var capabilitiesJson domain.FeedCapabilities
			if err = json.Unmarshal([]byte(capabilitiesJSONString.String), &capabilitiesJson); err != nil {
				return nil, errors.Wrap(err, "error unmarshal capabilities")
			}
			f.Capabilities = &capabilitiesJson
		}

		feeds = append(feeds, f)
	}

	return feeds, nil
}

func (r *FeedRepo) GetLastRunDataByID(ctx context.Context, id int) (string, error) {
	queryBuilder := r.db.squirrel.
		Select("last_run_data").
		From("feed").
		Where(sq.Eq{"id": id})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return "", errors.Wrap(err, "error building query")
	}

	row := r.db.Handler.QueryRowContext(ctx, query, args...)
	if err := row.Err(); err != nil {
		return "", errors.Wrap(err, "error executing query")
	}

	var data sql.NullString

	if err := row.Scan(&data); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", domain.ErrRecordNotFound
		}

		return "", errors.Wrap(err, "error scanning row")
	}

	return data.String, nil
}

func (r *FeedRepo) Store(ctx context.Context, feed *domain.Feed) error {
	settings, err := json.Marshal(feed.Settings)
	if err != nil {
		return errors.Wrap(err, "error marshaling feed settings json data")
	}

	capabilities, err := json.Marshal(feed.Capabilities)
	if err != nil {
		return errors.Wrap(err, "error marshaling feed capabilities json data")
	}

	queryBuilder := r.db.squirrel.
		Insert("feed").
		Columns(
			"name",
			"type",
			"enabled",
			"url",
			"interval",
			"timeout",
			"categories",
			"capabilities",
			"api_key",
			"user_agent",
			"tls_skip_verify",
			"indexer_id",
			"settings",
		).
		Values(
			feed.Name,
			feed.Type,
			feed.Enabled,
			feed.URL,
			feed.Interval,
			feed.Timeout,
			pq.Array(formatCategoryIDs(feed.Categories)),
			capabilities,
			feed.ApiKey,
			feed.UserAgent,
			feed.TLSSkipVerify,
			feed.IndexerID,
			settings,
		).
		Suffix("RETURNING id").RunWith(r.db.Handler)

	var retID int

	if err := queryBuilder.QueryRowContext(ctx).Scan(&retID); err != nil {
		return errors.Wrap(err, "error executing query")
	}

	feed.ID = retID

	return nil
}

func (r *FeedRepo) Update(ctx context.Context, feed *domain.Feed) error {
	settings, err := json.Marshal(feed.Settings)
	if err != nil {
		return errors.Wrap(err, "error marshaling feed settings json data")
	}

	capabilities, err := json.Marshal(feed.Capabilities)
	if err != nil {
		return errors.Wrap(err, "error marshaling feed capabilities json data")
	}

	queryBuilder := r.db.squirrel.
		Update("feed").
		Set("name", feed.Name).
		Set("type", feed.Type).
		Set("enabled", feed.Enabled).
		Set("url", feed.URL).
		Set("interval", feed.Interval).
		Set("timeout", feed.Timeout).
		Set("max_age", feed.MaxAge).
		Set("categories", pq.Array(formatCategoryIDs(feed.Categories))).
		Set("capabilities", capabilities).
		Set("api_key", feed.ApiKey).
		Set("cookie", feed.Cookie).
		Set("user_agent", feed.UserAgent).
		Set("tls_skip_verify", feed.TLSSkipVerify).
		Set("settings", settings).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where(sq.Eq{"id": feed.ID})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	return nil
}

func (r *FeedRepo) UpdateCapabilities(ctx context.Context, feedID int, caps *domain.FeedCapabilities) error {
	capabilities, err := json.Marshal(caps)
	if err != nil {
		return errors.Wrap(err, "error marshaling feed capabilities json data")
	}

	queryBuilder := r.db.squirrel.
		Update("feed").
		Set("capabilities", capabilities).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where(sq.Eq{"id": feedID})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	return nil
}

// lastRunNow is the current time in UTC. The Postgres column has no time zone, so
// CURRENT_TIMESTAMP would store the session's wall clock, which is read back as UTC.
func lastRunNow() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func (r *FeedRepo) UpdateLastRun(ctx context.Context, feedID int) error {
	queryBuilder := r.db.squirrel.
		Update("feed").
		Set("last_run", lastRunNow()).
		Where(sq.Eq{"id": feedID})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	return nil
}

func (r *FeedRepo) UpdateLastRunWithData(ctx context.Context, feedID int, data string) error {
	queryBuilder := r.db.squirrel.
		Update("feed").
		Set("last_run", lastRunNow()).
		Set("last_run_data", data).
		Where(sq.Eq{"id": feedID})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	return nil
}

func (r *FeedRepo) ToggleEnabled(ctx context.Context, id int, enabled bool) error {
	var err error

	queryBuilder := r.db.squirrel.
		Update("feed").
		Set("enabled", enabled).
		Set("updated_at", sq.Expr("CURRENT_TIMESTAMP")).
		Where(sq.Eq{"id": id})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}
	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	return nil
}

func (r *FeedRepo) Delete(ctx context.Context, id int) error {
	queryBuilder := r.db.squirrel.
		Delete("feed").
		Where(sq.Eq{"id": id})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.Handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if rowsAffected, err := result.RowsAffected(); err != nil {
		return errors.Wrap(err, "error getting rows affected")
	} else if rowsAffected == 0 {
		return domain.ErrRecordNotFound
	}

	r.log.Debug().Int("feed_id", id).Msg("feed successfully deleted")

	return nil
}

func parseCategoryIDs(values []string) ([]int, error) {
	if len(values) == 0 {
		return nil, nil
	}

	parsed := make([]int, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		id, err := strconv.Atoi(value)
		if err != nil {
			return nil, errors.Wrap(err, "invalid category id")
		}
		parsed = append(parsed, id)
	}

	return parsed, nil
}

func formatCategoryIDs(values []int) []string {
	if len(values) == 0 {
		return []string{}
	}

	formatted := make([]string, 0, len(values))
	for _, value := range values {
		formatted = append(formatted, strconv.Itoa(value))
	}

	return formatted
}
