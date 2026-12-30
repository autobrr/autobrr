// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package domain

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/autobrr/rls"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewWebhookEvent(t *testing.T) {
	now := time.Now()
	payload := NotificationPayload{
		Event:          NotificationEventReleaseNew,
		Timestamp:      now,
		ReleaseName:    "Test.Release-Group",
		Indexer:        "MockIndexer",
		Protocol:       ReleaseProtocolTorrent,
		Implementation: ReleaseImplementationIRC,
		Filter:         "TestFilter",
		FilterID:       1,
	}

	release := &Release{
		Type:            rls.Movie,
		TorrentName:     "Test.Release-Group",
		Title:           "Test Release",
		Resolution:      "1080p",
		Source:          "WEB-DL",
		Codec:           []string{"H.264"},
		Size:            1234567,
		Seeders:         10,
		Leechers:        5,
		Freeleech:       true,
		MediaProcessing: "Encode",
		Indexer:         IndexerMinimal{Identifier: "mock_indexer"},
	}

	// set release on payload
	payload.Release = release

	id := "test-uuid-123"
	result := NewWebhookEvent(payload.Event, payload, id)

	assert.Equal(t, WebhookEventReleaseNew, result.Event)
	assert.Equal(t, id, result.ID)
	assert.Equal(t, now, result.Timestamp)
	assert.Equal(t, "1.0", result.Version)

	// Verify Data
	require.NotNil(t, result.Data)

	// Release Data
	require.NotNil(t, result.Data.Release)
	assert.Equal(t, "Test.Release-Group", result.Data.Release.Name)
	assert.Equal(t, "Test Release", result.Data.Release.Title)
	assert.Equal(t, "1080p", result.Data.Release.Resolution)
	assert.Equal(t, uint64(1234567), result.Data.Release.Size)

	// Indexer Data
	require.NotNil(t, result.Data.Indexer)
	assert.Equal(t, "MockIndexer", result.Data.Indexer.Name)
	assert.Equal(t, "mock_indexer", result.Data.Indexer.Identifier)

	// Filter Data
	require.NotNil(t, result.Data.Filter)
	assert.Equal(t, "TestFilter", result.Data.Filter.Name)
	assert.Equal(t, 1, result.Data.Filter.ID)

	// Action Data should be nil for this event type
	assert.Nil(t, result.Data.Action)
}

func TestNewWebhookEvent_Action(t *testing.T) {
	now := time.Now()
	payload := NotificationPayload{
		Event:        NotificationEventPushApproved,
		Timestamp:    now,
		Action:       "TestAction",
		ActionType:   ActionTypeExec,
		ActionClient: "qBittorrent",
		Status:       ReleasePushStatusApproved,
	}

	id := "test-uuid-456"
	result := NewWebhookEvent(payload.Event, payload, id)

	assert.Equal(t, WebhookEventActionApproved, result.Event)
	require.NotNil(t, result.Data.Action)
	assert.Equal(t, "TestAction", result.Data.Action.Name)
	assert.Equal(t, "EXEC", result.Data.Action.Type)

	require.NotNil(t, result.Data.Result)
	assert.Equal(t, "PUSH_APPROVED", result.Data.Result.Status)
}

func TestNewWebhookEvent_NilRelease(t *testing.T) {
	now := time.Now()
	payload := NotificationPayload{
		Event:     NotificationEventTest,
		Timestamp: now,
	}

	id := "test-uuid-789"
	result := NewWebhookEvent(payload.Event, payload, id)

	assert.Equal(t, WebhookEventTest, result.Event)
	assert.Equal(t, id, result.ID)
	assert.Nil(t, result.Data.Release)
}

func TestNotification_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		notification Notification
		wantErr      string
	}{
		{name: "notifiarr valid", notification: Notification{Type: NotificationTypeNotifiarr, APIKey: "0b6c2a3e-9f1d-4c8a-b7e2-5d4f3a2b1c0d"}},
		{name: "notifiarr missing api key", notification: Notification{Type: NotificationTypeNotifiarr}, wantErr: "missing notifiarr api key"},
		{name: "notifiarr short api key", notification: Notification{Type: NotificationTypeNotifiarr, APIKey: "abc123"}, wantErr: "notifiarr api key must be"},
		{name: "notifiarr api key with whitespace", notification: Notification{Type: NotificationTypeNotifiarr, APIKey: " 0b6c2a3e-9f1d-4c8a-b7e2-5d4f3a2b1c0"}, wantErr: "notifiarr api key must be"},
		{name: "notifiarr uppercase api key", notification: Notification{Type: NotificationTypeNotifiarr, APIKey: "0B6C2A3E-9F1D-4C8A-B7E2-5D4F3A2B1C0D"}, wantErr: "notifiarr api key must be"},
		{name: "discord missing webhook", notification: Notification{Type: NotificationTypeDiscord}, wantErr: "missing webhook url"},
		{name: "lunasea missing webhook", notification: Notification{Type: NotificationTypeLunaSea}, wantErr: "missing webhook url"},
		{name: "webhook missing url", notification: Notification{Type: NotificationTypeWebhook}, wantErr: "missing webhook url"},
		{name: "gotify missing token", notification: Notification{Type: NotificationTypeGotify, Host: "https://gotify.example.com"}, wantErr: "missing gotify application token"},
		{name: "wxpusher valid", notification: Notification{Type: NotificationTypeWxPusher, Token: "SPT_example"}},
		{name: "wxpusher missing SPT", notification: Notification{Type: NotificationTypeWxPusher}, wantErr: "invalid WxPusher Simple Push token"},
		{name: "wxpusher wrong token type", notification: Notification{Type: NotificationTypeWxPusher, Token: "AT_example"}, wantErr: "invalid WxPusher Simple Push token"},
		{name: "wxpusher multiple recipients", notification: Notification{Type: NotificationTypeWxPusher, Token: "SPT_one,SPT_two"}, wantErr: "invalid WxPusher Simple Push token"},
		{name: "bark missing host", notification: Notification{Type: NotificationTypeBark, Token: "key"}, wantErr: "missing bark server url"},
		{name: "bark missing device key", notification: Notification{Type: NotificationTypeBark, Host: "https://api.day.app"}, wantErr: "missing bark device key"},
		{name: "bark host without scheme", notification: Notification{Type: NotificationTypeBark, Host: "api.day.app", Token: "key"}, wantErr: "bark server url must be an http or https url"},
		{name: "bark host with unsupported scheme", notification: Notification{Type: NotificationTypeBark, Host: "ftp://api.day.app", Token: "key"}, wantErr: "bark server url must be an http or https url"},
		{name: "bark host without hostname", notification: Notification{Type: NotificationTypeBark, Host: "http://:8080", Token: "key"}, wantErr: "bark server url must be an http or https url"},
		{name: "bark host with query", notification: Notification{Type: NotificationTypeBark, Host: "https://api.day.app?device_key=other", Token: "key"}, wantErr: "bark server url must be an http or https url without query parameters"},
		{name: "bark host with whitespace", notification: Notification{Type: NotificationTypeBark, Host: "https://api.day.app ", Token: "key"}, wantErr: "bark server url must be an http or https url"},
		{name: "bark valid", notification: Notification{Type: NotificationTypeBark, Host: "https://api.day.app", Token: "key"}},
		{name: "bark self-hosted with credentials and prefix", notification: Notification{Type: NotificationTypeBark, Host: "http://user:pass@bark.local:8080/bark/", Token: "key"}},
		{name: "ntfy missing host", notification: Notification{Type: NotificationTypeNtfy}, wantErr: "missing url"},
		{name: "shoutrrr missing host", notification: Notification{Type: NotificationTypeShoutrrr}, wantErr: "missing url"},
		{name: "pushover missing user key", notification: Notification{Type: NotificationTypePushover, APIKey: "token"}, wantErr: "missing pushover user key"},
		{name: "telegram missing chat id", notification: Notification{Type: NotificationTypeTelegram, Token: "token"}, wantErr: "missing telegram chat id"},
		{name: "telegram valid", notification: Notification{Type: NotificationTypeTelegram, Token: "token", Channel: "123"}},
		{name: "builtin", notification: Notification{Type: NotificationTypeBuiltin}},
		{name: "missing type", notification: Notification{}, wantErr: "unsupported notification type"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.notification.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}

			assert.ErrorIs(t, err, ErrNotificationInvalid)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestNewWebhookEvent_ListRefresh(t *testing.T) {
	tests := []struct {
		name  string
		event NotificationEvent
		want  WebhookEventType
		err   string
	}{
		{name: "success", event: NotificationEventListRefreshSuccess, want: WebhookEventListRefreshSuccess},
		{name: "error", event: NotificationEventListRefreshError, want: WebhookEventListRefreshError, err: "client sonarr Sonarr not enabled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := NotificationPayload{
				Event:     tt.event,
				List:      "Sonarr TV",
				ListID:    3,
				ListType:  ListTypeSonarr,
				ListError: tt.err,
			}

			result := NewWebhookEvent(payload.Event, payload, "test-uuid")

			assert.Equal(t, tt.want, result.Event)
			require.NotNil(t, result.Data.List)
			assert.Equal(t, &WebhookList{ID: 3, Name: "Sonarr TV", Type: "SONARR", Error: tt.err}, result.Data.List)
		})
	}
}

func TestNewWebhookEvent_FeedRefresh(t *testing.T) {
	tests := []struct {
		name  string
		event NotificationEvent
		want  WebhookEventType
		err   string
	}{
		{name: "success", event: NotificationEventFeedRefreshSuccess, want: WebhookEventFeedRefreshSuccess},
		{name: "error", event: NotificationEventFeedRefreshError, want: WebhookEventFeedRefreshError, err: "error fetching feed items: unexpected status code: 503"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := NotificationPayload{
				Event:     tt.event,
				Feed:      "Mock Indexer",
				FeedID:    4,
				FeedType:  string(FeedTypeTorznab),
				FeedError: tt.err,
				Indexer:   "Mock Indexer",
			}

			result := NewWebhookEvent(payload.Event, payload, "test-uuid")

			assert.Equal(t, tt.want, result.Event)
			require.NotNil(t, result.Data.Feed)
			assert.Equal(t, &WebhookFeed{ID: 4, Name: "Mock Indexer", Type: "TORZNAB", Error: tt.err}, result.Data.Feed)
			require.NotNil(t, result.Data.Indexer)
			assert.Equal(t, "Mock Indexer", result.Data.Indexer.Name)
		})
	}
}

func TestNewWebhookEvent_IRC(t *testing.T) {
	tests := []struct {
		name    string
		event   NotificationEvent
		want    WebhookEventType
		message string
	}{
		{name: "disconnected", event: NotificationEventIRCDisconnected, want: WebhookEventIRCDisconnected},
		{name: "reconnected", event: NotificationEventIRCReconnected, want: WebhookEventIRCReconnected},
		{name: "stopped", event: NotificationEventIRCDisconnected, want: WebhookEventIRCDisconnected, message: "Network: P2P-Network stopped after repeated short-lived connections"},
		{name: "unhealthy", event: NotificationEventIRCUnhealthy, want: WebhookEventIRCUnhealthy, message: "P2P-Network: #announce: InviteFailed"},
		{name: "healthy", event: NotificationEventIRCHealthy, want: WebhookEventIRCHealthy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := NotificationPayload{
				Event:      tt.event,
				IRCNetwork: "P2P-Network",
				IRCMessage: tt.message,
			}

			result := NewWebhookEvent(payload.Event, payload, "test-uuid")

			assert.Equal(t, tt.want, result.Event)
			require.NotNil(t, result.Data.IRC)
			assert.Equal(t, &WebhookIRC{Network: "P2P-Network", Message: tt.message}, result.Data.IRC)
		})
	}
}

func TestNotification_MarshalJSON_RedactsSecrets(t *testing.T) {
	t.Parallel()

	n := Notification{
		Type:     NotificationTypeDiscord,
		Webhook:  "https://discord.com/api/webhooks/1/secret",
		Token:    "token",
		APIKey:   "api-key",
		Password: "password",
	}

	data, err := json.Marshal(n)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	for _, field := range []string{"webhook", "token", "api_key", "password"} {
		assert.Equal(t, RedactedStr, got[field], field)
	}

	data, err = json.Marshal(Notification{Type: NotificationTypeDiscord})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, "", got["webhook"])
}

func TestNotification_RestoreSecrets(t *testing.T) {
	t.Parallel()

	saved := Notification{Type: NotificationTypeNtfy, Webhook: "webhook", Token: "token", APIKey: "api-key", Password: "password"}
	redacted := Notification{Webhook: RedactedStr, Token: RedactedStr, APIKey: RedactedStr, Password: RedactedStr}

	sameType := redacted
	sameType.Type = NotificationTypeNtfy
	sameType.RestoreSecrets(&saved)
	assert.Equal(t, saved, sameType)

	otherType := redacted
	otherType.Type = NotificationTypeGotify
	otherType.RestoreSecrets(&saved)
	assert.Equal(t, Notification{Type: NotificationTypeGotify}, otherType)

	entered := Notification{Type: NotificationTypeGotify, Token: "new-token"}
	entered.RestoreSecrets(&saved)
	assert.Equal(t, "new-token", entered.Token)
}
