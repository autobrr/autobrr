// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package notification

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/require"
)

func TestWxPusherSender(t *testing.T) {
	t.Parallel()
	cfg := &domain.Notification{ID: 7, Enabled: true, Type: domain.NotificationTypeWxPusher, Token: "SPT_example", Events: []string{"FEED_REFRESH_ERROR"}}
	service := &Service{}
	routes := newRoutingSnapshot()
	service.setNotification(routes, cfg)
	require.Empty(t, routes.resolve(domain.NotificationEventFeedRefreshSuccess, 0))
	senders := routes.resolve(domain.NotificationEventFeedRefreshError, 0)
	require.Len(t, senders, 1)
	sender := senders[0].(*wxPusherSender)
	require.Equal(t, "wxpusher", sender.Name())
	var sent string
	sender.send = func(_ context.Context, content string) error { sent = content; return nil }
	err := sender.Send(t.Context(), domain.NotificationPayload{
		Event:   domain.NotificationEventFeedRefreshError,
		Subject: "private subject", Message: "private body", URL: "https://private.invalid",
		ReleaseName: "private name", Filter: "private filter", Indexer: "private indexer",
	})
	require.NoError(t, err)
	require.Equal(t, "autobrr: Feed Refresh Error", sent)

	cfg.Enabled = false
	service.setNotification(routes, cfg)
	require.Empty(t, routes.resolve(domain.NotificationEventFeedRefreshError, 0))
	cfg.Enabled = true
	cfg.Token = ""
	service.setNotification(routes, cfg)
	require.Empty(t, routes.resolve(domain.NotificationEventFeedRefreshError, 0))
}

func TestWxPusherSavedToken(t *testing.T) {
	t.Parallel()
	original := domain.Notification{ID: 7, Enabled: true, Type: domain.NotificationTypeWxPusher, Token: "SPT_example"}
	repo := newTestNotificationRepo([]domain.Notification{original}, nil)
	service := newTestService(repo)
	data, err := json.Marshal(original)
	require.NoError(t, err)
	require.NotContains(t, string(data), original.Token)

	var edited domain.Notification
	require.NoError(t, json.Unmarshal(data, &edited))
	require.Equal(t, domain.RedactedStr, edited.Token)
	edited.Name = "Phone"
	require.NoError(t, service.Update(t.Context(), &edited))
	stored, err := repo.FindByID(t.Context(), original.ID)
	require.NoError(t, err)
	require.Equal(t, original.Token, stored.Token)

	changed := domain.Notification{ID: original.ID, Enabled: true, Type: domain.NotificationTypeGotify, Host: "https://example.invalid", Token: domain.RedactedStr}
	require.ErrorIs(t, service.Update(t.Context(), &changed), domain.ErrNotificationInvalid)
	require.Empty(t, changed.Token)
	changed.Token = domain.RedactedStr
	require.ErrorIs(t, service.Test(t.Context(), &changed), domain.ErrNotificationInvalid)
	require.Empty(t, changed.Token)
}
