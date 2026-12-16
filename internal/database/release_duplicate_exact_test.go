// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build integration

package database

import (
	"fmt"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestReleaseRepo_CheckIsDuplicateReleaseExactName covers the "exact release" profile, which
// wants the release name and the hash. The hash is built from the normalized title, which drops
// the episode number, so two episodes of the same show share it and the hash alone reports the
// next episode as a duplicate of the previous one.
func TestReleaseRepo_CheckIsDuplicateReleaseExactName(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		filterRepo := NewFilterRepo(log, db)
		actionRepo := NewActionRepo(log, db)
		releaseRepo := NewReleaseRepo(log, db)

		mockIndexer := domain.IndexerMinimal{ID: 0, Name: "Mock", Identifier: "mock", IdentifierExternal: "Mock"}
		actionMock := &domain.Action{Name: "Test", Type: domain.ActionTypeTest, Enabled: true}
		filterMock := getMockFilterDuplicates()

		err := filterRepo.Store(ctx, filterMock)
		require.NoError(t, err)

		createdFilters, err := filterRepo.ListFilters(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, createdFilters)

		actionMock.FilterID = filterMock.ID

		err = actionRepo.Store(ctx, actionMock)
		require.NoError(t, err)

		tests := []struct {
			name          string
			releaseTitle  string
			existingTitle string
			isDuplicate   bool
		}{
			{
				name:          "another episode of the same show",
				existingTitle: "[SubsPlease] Ascendance of a Bookworm - 22 [2026][Web][MKV][h264][1080p][AAC 2.0][Softsubs (SubsPlease)]",
				releaseTitle:  "[SubsPlease] Ascendance of a Bookworm - 23 [2026][Web][MKV][h264][1080p][AAC 2.0][Softsubs (SubsPlease)]",
				isDuplicate:   false,
			},
			{
				name:          "the same release again",
				existingTitle: "[SubsPlease] Ascendance of a Bookworm - 23 [2026][Web][MKV][h264][1080p][AAC 2.0][Softsubs (SubsPlease)]",
				releaseTitle:  "[SubsPlease] Ascendance of a Bookworm - 23 [2026][Web][MKV][h264][1080p][AAC 2.0][Softsubs (SubsPlease)]",
				isDuplicate:   true,
			},
		}

		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s [%s]", tt.name, dbType), func(t *testing.T) {
				mockRel := domain.NewRelease(mockIndexer)
				mockRel.ParseString(tt.existingTitle)
				mockRel.FilterID = filterMock.ID
				require.NoError(t, releaseRepo.Store(ctx, mockRel))

				ras := &domain.ReleaseActionStatus{
					Status:     domain.ReleasePushStatusApproved,
					Action:     "test",
					ActionID:   int64(actionMock.ID),
					Type:       domain.ActionTypeTest,
					Rejections: []string{},
					Filter:     "Test filter",
					FilterID:   int64(filterMock.ID),
					ReleaseID:  mockRel.ID,
					Timestamp:  time.Now(),
				}
				require.NoError(t, releaseRepo.StoreReleaseActionStatus(ctx, ras))

				compareRel := domain.NewRelease(mockIndexer)
				compareRel.ParseString(tt.releaseTitle)

				profile := &domain.DuplicateReleaseProfile{ReleaseName: true, Hash: true}
				isDuplicate, err := releaseRepo.CheckIsDuplicateRelease(ctx, profile, compareRel)
				require.NoError(t, err)
				assert.Equal(t, tt.isDuplicate, isDuplicate)

				_ = releaseRepo.Delete(ctx, &domain.DeleteReleaseRequest{OlderThan: 0})
			})
		}

		_ = actionRepo.Delete(ctx, &domain.DeleteActionRequest{ActionId: actionMock.ID})
		_ = filterRepo.Delete(ctx, createdFilters[0].ID)
	}
}
