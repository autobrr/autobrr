// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package notification

import (
	"context"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/notification/services/wxpusher"

	"github.com/rs/zerolog"
)

type wxPusherSender struct {
	baseSender
	send func(context.Context, string) error
}

// NewWxPusherSender creates a sender for a single personal WxPusher inbox.
func NewWxPusherSender(log zerolog.Logger, settings *domain.Notification) *wxPusherSender {
	return &wxPusherSender{
		baseSender: newBaseSender("wxpusher", settings),
		send:       wxpusher.NewSender(log, settings.Token).SendMessage,
	}
}

func (s *wxPusherSender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	// The body and URL can contain private names, messages and credentials.
	return s.send(ctx, "autobrr: "+BuildTitle(payload.Event))
}
