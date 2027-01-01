// Copyright (c) 2021 - 2027, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build integration

package database

import (
	"strings"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterRepo_FixedWeekStartsOnMonday(t *testing.T) {
	db := testDBs["sqlite"].db

	expr := fixedWindowStartSQLite[domain.FilterMaxDownloadsWeek]
	require.Contains(t, expr, "'now', 'localtime'")

	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

	for i := range 7 {
		now := monday.AddDate(0, 0, i).Add(12 * time.Hour)

		t.Run(now.Weekday().String(), func(t *testing.T) {
			query := "SELECT " + strings.Replace(expr, "'now', 'localtime'", "'"+now.Format(time.DateTime)+"'", 1)

			var start string
			err := db.Handler.QueryRowContext(t.Context(), query).Scan(&start)
			require.NoError(t, err)
			assert.Equal(t, monday.Format(time.DateTime), start)
		})
	}
}
