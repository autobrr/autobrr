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

func getMockFeed() *domain.Feed {
	settings := &domain.FeedSettingsJSON{
		DownloadType: domain.FeedDownloadTypeTorrent,
	}

	return &domain.Feed{
		Name:      "ExampleFeed",
		Type:      "RSS",
		Enabled:   true,
		URL:       "https://example.com/feed",
		Interval:  15,
		Timeout:   30,
		ApiKey:    "API_KEY_HERE",
		IndexerID: 1,
		Settings:  settings,
	}
}

func TestFeedRepo_Store(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)
		mockData := getMockFeed()
		indexerMockData := getMockIndexer()

		t.Run(fmt.Sprintf("Store_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			mockData.IndexerID = int(indexer.ID)

			// Execute
			err = repo.Store(ctx, mockData)
			require.NoError(t, err)

			// Verify
			feed, err := repo.FindByID(ctx, mockData.ID)
			require.NoError(t, err)
			assert.Equal(t, mockData.Name, feed.Name)
			assert.Equal(t, mockData.Type, feed.Type)
			assert.Equal(t, mockData.Enabled, feed.Enabled)
			assert.Equal(t, mockData.URL, feed.URL)
			assert.Equal(t, mockData.Interval, feed.Interval)

			// Cleanup
			_ = repo.Delete(ctx, mockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("Store_Fails_Missing_Wrong_Foreign_Key [%s]", dbType), func(t *testing.T) {
			// Execute
			err := repo.Store(ctx, mockData)
			assert.Error(t, err)

			// Cleanup
			_ = repo.Delete(ctx, mockData.ID)
		})
	}
}

func TestFeedRepo_Update(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)
		mockData := getMockFeed()
		indexerMockData := getMockIndexer()

		t.Run(fmt.Sprintf("Update_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			mockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, mockData)
			require.NoError(t, err)

			// Update data
			mockData.Name = "NewName"
			mockData.Type = "NewType"

			// Execute
			err = repo.Update(ctx, mockData)
			require.NoError(t, err)

			// Verify
			updatedFeed, err := repo.FindByID(ctx, mockData.ID)
			require.NoError(t, err)
			assert.Equal(t, "NewName", updatedFeed.Name)
			assert.Equal(t, "NewType", updatedFeed.Type)

			// Cleanup
			_ = repo.Delete(ctx, mockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("Update_Fails_Non_Existing_Feed [%s]", dbType), func(t *testing.T) {
			// Setup
			nonExistingFeed := getMockFeed()
			nonExistingFeed.ID = 9999

			// Execute
			err := repo.Update(ctx, nonExistingFeed)
			assert.ErrorContains(t, err, "sql: no rows in result set")
		})

	}
}

func TestFeedRepo_Delete(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)
		mockData := getMockFeed()
		indexerMockData := getMockIndexer()

		t.Run(fmt.Sprintf("Delete_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			mockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, mockData)
			require.NoError(t, err)

			// Execute
			err = repo.Delete(ctx, mockData.ID)
			require.NoError(t, err)

			// Verify
			_, err = repo.FindByID(ctx, mockData.ID)
			assert.Error(t, err)

			// Cleanup
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("Delete_Fails_Non_Existing_Feed [%s]", dbType), func(t *testing.T) {
			// Execute
			err := repo.Delete(ctx, 9999)
			assert.ErrorContains(t, err, "sql: no rows in result set")
		})
	}
}

func TestFeedRepo_FindByID(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)
		mockData := getMockFeed()
		indexerMockData := getMockIndexer()

		t.Run(fmt.Sprintf("FindByID_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			mockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, mockData)
			require.NoError(t, err)

			// Execute
			feed, err := repo.FindByID(ctx, mockData.ID)
			require.NoError(t, err)

			// Verify
			assert.Equal(t, mockData.Name, feed.Name)
			assert.Equal(t, mockData.Type, feed.Type)
			assert.Equal(t, mockData.Enabled, feed.Enabled)
			assert.Equal(t, mockData.URL, feed.URL)
			assert.Equal(t, mockData.Interval, feed.Interval)

			// Cleanup
			_ = repo.Delete(ctx, mockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("FindByID_Fails_Wrong_ID [%s]", dbType), func(t *testing.T) {
			// Execute
			feed, err := repo.FindByID(ctx, -1)
			assert.Error(t, err)
			assert.Nil(t, feed)
		})

	}
}

func TestFeedRepo_FindOne(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)
		mockData := getMockFeed()
		indexerMockData := getMockIndexer()

		t.Run(fmt.Sprintf("FindByIndexerIdentifier_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			mockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, mockData)
			require.NoError(t, err)

			// Execute
			feed, err := repo.FindOne(ctx, domain.FindOneParams{IndexerIdentifier: indexer.Identifier})
			require.NoError(t, err)

			// Verify
			require.NotNil(t, feed)
			assert.Equal(t, mockData.Name, feed.Name)
			assert.Equal(t, mockData.Type, feed.Type)
			assert.Equal(t, mockData.Enabled, feed.Enabled)
			assert.Equal(t, mockData.URL, feed.URL)
			assert.Equal(t, mockData.Interval, feed.Interval)

			// Cleanup
			_ = repo.Delete(ctx, mockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("FindByIndexerIdentifier_Fails_Wrong_Identifier [%s]", dbType), func(t *testing.T) {
			// Execute
			feed, err := repo.FindOne(ctx, domain.FindOneParams{IndexerIdentifier: "wrong-identifier"})
			assert.Error(t, err)
			assert.Nil(t, feed)
		})
	}
}

func TestFeedRepo_Find(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)

		indexerMockData := getMockIndexer()
		feedMockData1 := getMockFeed()
		feedMockData2 := getMockFeed()
		// Change some values in feedMockData2 for variety
		feedMockData2.Name = "Different Feed"
		feedMockData2.URL = "http://different.url"

		t.Run(fmt.Sprintf("Find_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData1.IndexerID = int(indexer.ID)
			feedMockData2.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feedMockData1)
			require.NoError(t, err)
			err = repo.Store(ctx, feedMockData2)
			require.NoError(t, err)

			// Execute
			feeds, err := repo.Find(ctx)
			require.NoError(t, err)

			// Verify
			assert.Len(t, feeds, 2)

			// Cleanup
			for _, feed := range feeds {
				_ = repo.Delete(ctx, feed.ID)
			}
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("Find_Fails_EmptyDB [%s]", dbType), func(t *testing.T) {
			// Execute
			feeds, err := repo.Find(ctx)

			// Verify
			require.NoError(t, err)
			assert.Empty(t, feeds)
		})

	}
}

func TestFeedRepo_GetLastRunDataByID(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)

		indexerMockData := getMockIndexer()
		feedMockData := getMockFeed()
		feedMockData.LastRunData = "Some data"

		t.Run(fmt.Sprintf("GetLastRunDataByID_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feedMockData)
			require.NoError(t, err)
			err = repo.UpdateLastRunWithData(ctx, feedMockData.ID, feedMockData.LastRunData)
			require.NoError(t, err)
			// Execute
			data, err := repo.GetLastRunDataByID(ctx, feedMockData.ID)
			require.NoError(t, err)

			// Verify
			assert.Equal(t, "Some data", data)

			// Cleanup
			_ = repo.Delete(ctx, feedMockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("GetLastRunDataByID_Fails_InvalidID [%s]", dbType), func(t *testing.T) {
			// Execute
			_, err := repo.GetLastRunDataByID(ctx, -1)

			// Verify
			assert.Error(t, err)
		})

		t.Run(fmt.Sprintf("GetLastRunDataByID_Fails_NullData [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData.IndexerID = int(indexer.ID)
			feedMockData.LastRunData = ""
			err = repo.Store(ctx, feedMockData)
			require.NoError(t, err)

			// Execute
			data, err := repo.GetLastRunDataByID(ctx, feedMockData.ID)
			require.NoError(t, err)

			// Verify
			assert.Empty(t, data)

			// Cleanup
			_ = repo.Delete(ctx, feedMockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})
	}
}

func TestFeedRepo_UpdateLastRun(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)

		indexerMockData := getMockIndexer()
		feedMockData := getMockFeed()

		t.Run(fmt.Sprintf("UpdateLastRun_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feedMockData)
			require.NoError(t, err)

			// Execute
			err = repo.UpdateLastRun(ctx, feedMockData.ID)
			require.NoError(t, err)

			// Verify
			updatedFeed, err := repo.Find(ctx)
			require.NoError(t, err)
			require.NotEmpty(t, updatedFeed)
			assert.True(t, updatedFeed[0].LastRun.After(time.Now().Add(-1*time.Minute)))

			// Cleanup
			_ = repo.Delete(ctx, feedMockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("UpdateLastRun_Fails_InvalidID [%s]", dbType), func(t *testing.T) {
			// Execute
			err := repo.UpdateLastRun(ctx, -1)

			// Verify
			assert.Error(t, err)
		})
	}
}

func TestFeedRepo_UpdateLastRun_PostgresTimeZone(t *testing.T) {
	ctx := t.Context()
	log := setupLoggerForTest()

	for _, timeZone := range []string{"America/New_York", "Asia/Kolkata"} {
		t.Run(timeZone, func(t *testing.T) {
			// Setup
			db, err := NewDB(&domain.Config{
				DatabaseType: "postgres",
				DatabaseDSN:  testDBs["postgres"].db.DSN + "&timezone=" + timeZone,
			}, log)
			require.NoError(t, err)
			require.NoError(t, db.Open())
			defer db.Close()

			var sessionTimeZone string
			err = db.Handler.QueryRowContext(ctx, "SHOW timezone").Scan(&sessionTimeZone)
			require.NoError(t, err)
			require.Equal(t, timeZone, sessionTimeZone)

			repo := NewFeedRepo(log, db)
			indexerRepo := NewIndexerRepo(log, db)

			indexer, err := indexerRepo.Store(ctx, getMockIndexer())
			require.NoError(t, err)
			defer indexerRepo.Delete(ctx, int(indexer.ID))

			feed := getMockFeed()
			feed.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feed)
			require.NoError(t, err)
			defer repo.Delete(ctx, feed.ID)

			// Execute
			err = repo.UpdateLastRun(ctx, feed.ID)
			require.NoError(t, err)

			// Verify
			updated, err := repo.FindByID(ctx, feed.ID)
			require.NoError(t, err)
			assert.WithinDuration(t, time.Now(), updated.LastRun, time.Minute)

			// Execute
			err = repo.UpdateLastRunWithData(ctx, feed.ID, "newData")
			require.NoError(t, err)

			// Verify
			updated, err = repo.FindByID(ctx, feed.ID)
			require.NoError(t, err)
			assert.WithinDuration(t, time.Now(), updated.LastRun, time.Minute)
		})
	}
}

func TestFeedRepo_UpdateLastRunWithData(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)

		indexerMockData := getMockIndexer()
		feedMockData := getMockFeed()

		t.Run(fmt.Sprintf("UpdateLastRunWithData_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feedMockData)
			require.NoError(t, err)

			// Execute
			err = repo.UpdateLastRunWithData(ctx, feedMockData.ID, "newData")
			require.NoError(t, err)

			// Verify
			updatedFeed, err := repo.Find(ctx)
			require.NoError(t, err)
			require.NotEmpty(t, updatedFeed)
			assert.True(t, updatedFeed[0].LastRun.After(time.Now().Add(-1*time.Minute)))

			// Cleanup
			_ = repo.Delete(ctx, feedMockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("UpdateLastRunWithData_Fails_InvalidID [%s]", dbType), func(t *testing.T) {
			// Execute
			err := repo.UpdateLastRunWithData(ctx, -1, "data")

			// Verify
			assert.Error(t, err)
		})
	}
}

func TestFeedRepo_ToggleEnabled(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()
		repo := NewFeedRepo(log, db)
		indexerRepo := NewIndexerRepo(log, db)

		indexerMockData := getMockIndexer()
		feedMockData := getMockFeed()

		t.Run(fmt.Sprintf("ToggleEnabled_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			indexer, err := indexerRepo.Store(ctx, indexerMockData)
			require.NoError(t, err)
			feedMockData.IndexerID = int(indexer.ID)
			err = repo.Store(ctx, feedMockData)
			require.NoError(t, err)

			// Execute & Verify
			err = repo.ToggleEnabled(ctx, feedMockData.ID, false)
			require.NoError(t, err)
			updatedFeed, err := repo.FindByID(ctx, feedMockData.ID)
			require.NoError(t, err)
			require.NotNil(t, updatedFeed)
			assert.False(t, updatedFeed.Enabled)

			// Cleanup
			_ = repo.Delete(ctx, feedMockData.ID)
			_ = indexerRepo.Delete(ctx, int(indexer.ID))
		})

		t.Run(fmt.Sprintf("ToggleEnabled_Fails_InvalidID [%s]", dbType), func(t *testing.T) {
			// Execute
			err := repo.ToggleEnabled(ctx, -1, true)

			// Verify
			assert.Error(t, err)
		})
	}
}
