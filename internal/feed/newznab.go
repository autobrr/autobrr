// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package feed

import (
	"context"
	"strconv"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/pkg/newznab"

	"github.com/rs/zerolog"
)

type newznabSource struct {
	log    zerolog.Logger
	feed   *domain.Feed
	client *newznab.Client
}

func (s *newznabSource) fetch(ctx context.Context, offset int) (*fetchResult, error) {
	feed, err := s.client.Search(ctx, "", s.feed.Categories, offset)
	if err != nil {
		return nil, err
	}

	res := &fetchResult{
		raw:     feed.Raw,
		entries: make([]entry, 0, len(feed.Items)),
		items:   len(feed.Items),
		limit:   feed.Limit,
		total:   feed.Total,
	}

	for _, item := range feed.Items {
		if item.GUID == "" {
			s.log.Error().Str("title", item.Title).Msg("item missing GUID")
			continue
		}

		res.entries = append(res.entries, entry{
			key:     item.GUID,
			title:   item.Title,
			pubDate: item.PubDate.Time,
			// indexers that carry both can list the torrent first and add the NZB later
			pending: item.IsTorrentOnly(),
			release: func() *domain.Release { return s.toRelease(item) },
		})
	}

	return res, nil
}

func (s *newznabSource) caps(ctx context.Context) (*domain.FeedCapabilities, error) {
	caps, err := s.client.GetCaps(ctx)
	if err != nil {
		return nil, err
	}

	return domain.NewFeedCapabilitiesFromNewznab(caps), nil
}

func (s *newznabSource) toRelease(item *newznab.FeedItem) *domain.Release {
	rls := domain.NewRelease(s.feed.Indexer)
	rls.Implementation = domain.ReleaseImplementationNewznab
	rls.Protocol = domain.ReleaseProtocolNzb

	rls.TorrentName = item.Title
	rls.InfoURL = item.GUID

	rls.ParseString(item.Title)

	rls.MetaIMDB = domain.NormalizeIMDBID(item.ImdbId)
	rls.MetaTMDB = parseMetaID(item.TmdbId)
	rls.MetaTVDB = parseMetaID(item.TvdbId)
	rls.PublishDate = item.PubDate.Time

	rls.Size = item.Size

	if enclosure := item.NZBEnclosure(); enclosure != nil {
		rls.DownloadURL = enclosure.Url
		if rls.Size == 0 && enclosure.Length > item.Size {
			rls.Size = enclosure.Length
		}
	}

	rls.Category = item.Categories.MainName()

	// map newznab categories ID and Name into rls.Categories
	// so we can filter on both ID and Name
	for _, category := range item.Categories {
		rls.Categories = append(rls.Categories, []string{category.Name, strconv.Itoa(category.ID)}...)
	}

	return rls
}
