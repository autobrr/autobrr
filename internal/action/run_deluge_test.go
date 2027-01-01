// Copyright (c) 2021 - 2027, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package action

import (
	"testing"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_prepareDelugeOptions_sequentialDownload(t *testing.T) {
	s := &Service{}

	options, err := s.prepareDelugeOptions(&domain.Action{SequentialDownload: true})
	require.NoError(t, err)
	assert.Equal(t, new(true), options.V2.SequentialDownload)

	options, err = s.prepareDelugeOptions(&domain.Action{})
	require.NoError(t, err)
	assert.Nil(t, options.V2.SequentialDownload)
}
