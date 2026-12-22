// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"net/http"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
)

func TestService_runWebhook_ErrorsDoNotContainSecrets(t *testing.T) {
	s := &Service{httpClient: http.DefaultClient}

	err := s.runWebhook(t.Context(), &domain.Action{WebhookHost: "http://127.0.0.1:1/hook/secret?token=secret"})
	assert.ErrorContains(t, err, "127.0.0.1:1")
	assert.NotContains(t, err.Error(), "secret")
}
