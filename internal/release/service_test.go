// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package release

import (
	"context"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/events"
	"github.com/autobrr/autobrr/internal/filter"
	"github.com/autobrr/autobrr/internal/logger"
	"github.com/autobrr/autobrr/pkg/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Mock objects
type mockFilterService struct {
	filterService
	mock.Mock
}

func (m *mockFilterService) CheckFilter(ctx context.Context, f *domain.Filter, release *domain.Release) (bool, error) {
	args := m.Called(ctx, f, release)
	return args.Bool(0), args.Error(1)
}

func (m *mockFilterService) FindByIndexerIdentifier(ctx context.Context, indexer string) ([]*domain.Filter, error) {
	args := m.Called(ctx, indexer)
	return args.Get(0).([]*domain.Filter), args.Error(1)
}

type mockActionService struct {
	actionService
	mock.Mock
}

func (m *mockActionService) FindByFilterID(ctx context.Context, filterID int, active *bool, isTest bool) ([]*domain.Action, error) {
	args := m.Called(ctx, filterID, active, isTest)
	return args.Get(0).([]*domain.Action), args.Error(1)
}

type mockReleaseRepo struct {
	releaseRepo
	mock.Mock
}

func (m *mockReleaseRepo) Store(ctx context.Context, release *domain.Release) error {
	args := m.Called(ctx, release)
	return args.Error(0)
}

func (m *mockReleaseRepo) Update(ctx context.Context, release *domain.Release) error {
	args := m.Called(ctx, release)
	return args.Error(0)
}

func TestService_Process_PublishesEvent(t *testing.T) {
	log := logger.Mock()

	bus := events.NewEventBus(log)

	// Track if event was published
	published := false
	bus.OnReleaseNew(func(ctx context.Context, event events.ReleaseEvent) error {
		published = true
		return nil
	})

	// Minimal mock for FilterSvc
	filterSvc := &mockFilterService{}
	filterSvc.On("FindByIndexerIdentifier", mock.Anything, mock.Anything).Return([]*domain.Filter{{ID: 1, Name: "Test Filter", RejectReasons: domain.NewRejectionReasons()}}, nil)
	filterSvc.On("CheckFilter", mock.Anything, mock.Anything, mock.Anything).Return(true, nil)

	// Minimal mock for ActionSvc
	actionSvc := &mockActionService{}
	actionSvc.On("FindByFilterID", mock.Anything, 1, mock.Anything, false).Return([]*domain.Action{{ID: 1, Name: "Test Action"}}, nil)

	// Minimal mock for Repo
	repo := &mockReleaseRepo{}
	repo.On("Store", mock.Anything, mock.Anything).Return(nil)
	repo.On("Update", mock.Anything, mock.Anything).Return(nil)

	s := &Service{
		log:        log.With().Logger(),
		eventBus:   bus,
		filterSvc:  filterSvc,
		actionSvc:  actionSvc,
		repo:       repo,
		indexerSvc: nil, // Not used in this path
	}

	release := &domain.Release{
		TorrentName: "Test.Release-Group",
		Indexer:     domain.IndexerMinimal{Name: "MockIndexer", Identifier: "mock"},
	}

	s.Process(t.Context(), release)

	// s.bus.Publish is synchronous in EventBus when using standard Publish
	assert.True(t, published, "RELEASE_NEW event should have been published")
}

type checkFilterStub struct {
	filterService
	checked []string
	check   func(release *domain.Release) error
}

func (s *checkFilterStub) FindByIndexerIdentifier(_ context.Context, _ string) ([]*domain.Filter, error) {
	return []*domain.Filter{{ID: 1, Name: "filter", RejectReasons: domain.NewRejectionReasons()}}, nil
}

func (s *checkFilterStub) CheckFilter(_ context.Context, _ *domain.Filter, release *domain.Release) (bool, error) {
	s.checked = append(s.checked, release.TorrentName)
	return false, s.check(release)
}

func TestService_ProcessMultipleFromIndexer_ContinuesAfterFailedRelease(t *testing.T) {
	tests := []struct {
		name string
		fail func() error
	}{
		{name: "error", fail: func() error { return errors.New("download unavailable") }},
		{name: "panic", fail: func() error { panic("unexpected") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := logger.Mock()

			filterSvc := &checkFilterStub{check: func(release *domain.Release) error {
				if release.TorrentName == "first" {
					return tt.fail()
				}
				return nil
			}}

			s := &Service{log: log, eventBus: events.NewEventBus(log), filterSvc: filterSvc}

			releases := []*domain.Release{{TorrentName: "first"}, {TorrentName: "second"}, {TorrentName: "third"}}

			err := s.ProcessMultipleFromIndexer(t.Context(), releases, domain.IndexerMinimal{Name: "Mock", Identifier: "mock"})
			assert.NoError(t, err)
			assert.Equal(t, []string{"first", "second", "third"}, filterSvc.checked)
		})
	}
}

type indexerAPIServiceStub struct {
	calls   int
	torrent *domain.TorrentBasic
	err     error
}

func (s *indexerAPIServiceStub) GetTorrentByID(_ context.Context, _ string, _ string) (*domain.TorrentBasic, error) {
	s.calls++
	return s.torrent, s.err
}

type downloadServiceStub struct {
	calls int
	err   error
}

func (s *downloadServiceStub) DownloadRelease(_ context.Context, _ *domain.Release) error {
	s.calls++
	return s.err
}

func TestService_processFilters_AdditionalCheckFlags(t *testing.T) {
	tests := []struct {
		name    string
		indexer domain.IndexerMinimal
		filter  *domain.Filter
	}{
		{
			name:    "size_download",
			indexer: domain.IndexerMinimal{Name: "TorrentLeech", Identifier: "torrentleech"},
			filter:  &domain.Filter{ID: 1, Name: "size", MatchReleases: "*no.match*", MaxSize: "10GB"},
		},
		{
			name:    "size_api",
			indexer: domain.IndexerMinimal{Name: "GazelleGames", Identifier: "ggn"},
			filter:  &domain.Filter{ID: 1, Name: "size", MatchReleases: "*no.match*", MaxSize: "10GB"},
		},
		{
			name:    "uploader",
			indexer: domain.IndexerMinimal{Name: "Redacted", Identifier: "redacted"},
			filter:  &domain.Filter{ID: 1, Name: "uploader", MatchReleases: "*no.match*", MatchUploaders: "uploader1"},
		},
		{
			name:    "record_label",
			indexer: domain.IndexerMinimal{Name: "Orpheus", Identifier: "ops"},
			filter:  &domain.Filter{ID: 1, Name: "record label", MatchReleases: "*no.match*", MatchRecordLabels: "label1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := logger.Mock()

			apiSvc := &indexerAPIServiceStub{err: errors.New("api unavailable")}
			downloadSvc := &downloadServiceStub{err: errors.New("download unavailable")}

			actionSvc := &mockActionService{}
			actionSvc.On("FindByFilterID", mock.Anything, 2, mock.Anything, false).Return([]*domain.Action{}, nil)

			s := &Service{
				log:       log,
				filterSvc: filter.NewService(log, nil, nil, nil, apiSvc, nil, downloadSvc, nil),
				actionSvc: actionSvc,
			}

			release := &domain.Release{
				TorrentName: "WeCrashed.S01.DV.2160p.ATVP.WEB-DL.DDPA5.1.x265-NOSiViD",
				TorrentID:   "1",
				Indexer:     tt.indexer,
			}

			filters := []*domain.Filter{tt.filter, {ID: 2, Name: "no constraints"}}

			err := s.processFilters(t.Context(), filters, release)
			assert.NoError(t, err)

			assert.Equal(t, 0, apiSvc.calls)
			assert.Equal(t, 0, downloadSvc.calls)
			actionSvc.AssertCalled(t, "FindByFilterID", mock.Anything, 2, mock.Anything, false)
		})
	}
}

func TestService_processFilters_ReusesFetchedMetadata(t *testing.T) {
	log := logger.Mock()

	apiSvc := &indexerAPIServiceStub{torrent: &domain.TorrentBasic{Id: "1", Size: "1GB", Uploader: "uploader1", RecordLabel: "label1"}}
	downloadSvc := &downloadServiceStub{}

	actionSvc := &mockActionService{}
	actionSvc.On("FindByFilterID", mock.Anything, 2, mock.Anything, false).Return([]*domain.Action{}, nil)

	s := &Service{
		log:       log,
		filterSvc: filter.NewService(log, nil, nil, nil, apiSvc, nil, downloadSvc, nil),
		actionSvc: actionSvc,
	}

	release := &domain.Release{
		TorrentName: "Artist - Albumname [2008] [Single] - FLAC / Lossless / Log / 100% / Cue / CD",
		TorrentID:   "1",
		Indexer:     domain.IndexerMinimal{Name: "Redacted", Identifier: "redacted"},
	}

	filters := []*domain.Filter{
		{ID: 1, Name: "too small", MaxSize: "100MB"},
		{ID: 2, Name: "reuses metadata", MinSize: "500MB", MatchUploaders: "uploader1", MatchRecordLabels: "label1"},
	}

	err := s.processFilters(t.Context(), filters, release)
	assert.NoError(t, err)

	assert.Equal(t, 1, apiSvc.calls)
	assert.Equal(t, 0, downloadSvc.calls)
	assert.Equal(t, uint64(1000000000), release.Size)
	assert.Equal(t, "uploader1", release.Uploader)
	assert.Equal(t, "label1", release.RecordLabel)
	actionSvc.AssertCalled(t, "FindByFilterID", mock.Anything, 2, mock.Anything, false)
}

func TestCleanupJobKey_ToString(t *testing.T) {
	tests := []struct {
		name     string
		id       int
		expected string
	}{
		{
			name:     "ID 1",
			id:       1,
			expected: "release-cleanup-1",
		},
		{
			name:     "ID 42",
			id:       42,
			expected: "release-cleanup-42",
		},
		{
			name:     "ID 999",
			id:       999,
			expected: "release-cleanup-999",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := cleanupJobKey{id: tt.id}
			assert.Equal(t, tt.expected, key.ToString())
		})
	}
}

type retryRepoStub struct {
	releaseRepo

	release domain.Release
	status  *domain.ReleaseActionStatus
	stored  []domain.ReleaseActionStatus
}

func (s *retryRepoStub) Get(_ context.Context, _ *domain.GetReleaseRequest) (*domain.Release, error) {
	return new(s.release), nil
}

func (s *retryRepoStub) GetActionStatus(_ context.Context, _ *domain.GetReleaseActionStatusRequest) (*domain.ReleaseActionStatus, error) {
	return s.status, nil
}

func (s *retryRepoStub) StoreReleaseActionStatus(_ context.Context, status *domain.ReleaseActionStatus) error {
	s.stored = append(s.stored, *status)
	return nil
}

type retryActionServiceStub struct {
	actionService

	pushed *domain.Release
}

func (s *retryActionServiceStub) Get(_ context.Context, _ *domain.GetActionRequest) (*domain.Action, error) {
	return &domain.Action{ID: 1, Name: "radarr", Type: domain.ActionTypeRadarr}, nil
}

func (s *retryActionServiceStub) RunAction(_ context.Context, _ *domain.Action, release *domain.Release) ([]string, error) {
	s.pushed = release
	return nil, nil
}

type retryIndexerServiceStub struct {
	indexerService
}

func (s *retryIndexerServiceStub) GetBy(_ context.Context, _ domain.GetIndexerRequest) (*domain.Indexer, error) {
	return &domain.Indexer{ID: 1, Name: "TorrentLeech", Identifier: "torrentleech"}, nil
}

func TestService_Retry(t *testing.T) {
	tests := []struct {
		name         string
		status       *domain.ReleaseActionStatus
		wantFilter   string
		wantFilterID int
		wantErr      error
	}{
		{name: "same_filter", status: &domain.ReleaseActionStatus{ID: 1, ActionID: 1, ReleaseID: 1, Filter: "first", FilterID: 1}, wantFilter: "first", wantFilterID: 1},
		{name: "later_filter", status: &domain.ReleaseActionStatus{ID: 1, ActionID: 1, ReleaseID: 1, Filter: "second", FilterID: 2}, wantFilter: "second", wantFilterID: 2},
		{name: "status_without_filter", status: &domain.ReleaseActionStatus{ID: 1, ActionID: 1, ReleaseID: 1}, wantFilter: "first", wantFilterID: 1},
		{name: "status_of_other_release", status: &domain.ReleaseActionStatus{ID: 1, ActionID: 1, ReleaseID: 2, Filter: "second", FilterID: 2}, wantErr: domain.ErrRecordNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := logger.Mock()

			repo := &retryRepoStub{
				release: domain.Release{ID: 1, TorrentName: "Troy.2004.1080p.BluRay.x264-GRP", FilterName: "first", FilterID: 1},
				status:  tt.status,
			}
			actionSvc := &retryActionServiceStub{}

			s := &Service{log: log, eventBus: events.NewEventBus(log), repo: repo, actionSvc: actionSvc, indexerSvc: &retryIndexerServiceStub{}}

			err := s.Retry(t.Context(), &domain.ReleaseActionRetryReq{ReleaseId: 1, ActionStatusId: 1})
			assert.ErrorIs(t, err, tt.wantErr)

			if tt.wantErr != nil {
				assert.Nil(t, actionSvc.pushed)
				assert.Empty(t, repo.stored)
				return
			}

			assert.Equal(t, tt.wantFilter, actionSvc.pushed.FilterName)
			assert.Equal(t, tt.wantFilterID, actionSvc.pushed.FilterID)

			var statuses []domain.ReleasePushStatus
			for _, status := range repo.stored {
				statuses = append(statuses, status.Status)
				assert.Equal(t, tt.wantFilter, status.Filter)
				assert.Equal(t, int64(tt.wantFilterID), status.FilterID)
			}
			assert.Equal(t, []domain.ReleasePushStatus{domain.ReleasePushStatusPending, domain.ReleasePushStatusApproved}, statuses)
		})
	}
}
