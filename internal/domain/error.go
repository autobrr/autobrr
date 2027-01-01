// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package domain

import (
	"database/sql"

	"github.com/autobrr/autobrr/pkg/errors"
)

var (
	ErrRecordNotFound                 = sql.ErrNoRows
	ErrInvalidCredentials             = errors.New("invalid credentials")
	ErrUserAlreadyExists              = errors.New("only 1 user account is supported")
	ErrUpdateFailed                   = errors.New("update failed")
	ErrDeleteFailed                   = errors.New("delete failed")
	ErrNoActiveFiltersFoundForIndexer = errors.New("no active filters found for indexer")
	ErrUnexpectedLine                 = errors.New("unexpected line")
	ErrIndexerNotFound                = errors.New("indexer not found")
	ErrIndexerArchived                = errors.New("indexer is archived")
	ErrIndexerNotArchived             = errors.New("indexer is not archived")
	ErrIndexerInUse                   = errors.New("indexer is still used by filters")
	ErrNotificationNotFound           = errors.New("notification not found")
	ErrNotificationBuiltin            = errors.New("built-in notification can not be created, deleted or change type")
	ErrNotificationInvalid            = errors.New("invalid notification settings")
	ErrExternalFilterTypeUnsupported  = errors.New("unsupported external filter type")
	ErrFilterValueOutOfRange          = errors.New("value out of range")
	ErrIRCNetworkHandlerNotFound      = errors.New("could not find network handler")
	ErrIRCChannelNotFound             = errors.New("could not find channel")
	ErrIRCChannelNoAnnounceProcessor  = errors.New("channel has no announce processor")
	ErrMatrixRoomNotFound             = errors.New("room not found")
	ErrInvalidAPIKeyScopes            = errors.New("invalid api key scopes")
	ErrDownloadClientNotFound         = errors.New("download client not found")
)
