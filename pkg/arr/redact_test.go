// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package arr_test

import (
	"testing"

	"github.com/autobrr/autobrr/pkg/arr/lidarr"
	"github.com/autobrr/autobrr/pkg/arr/radarr"
	"github.com/autobrr/autobrr/pkg/arr/readarr"
	"github.com/autobrr/autobrr/pkg/arr/sonarr"
	"github.com/autobrr/autobrr/pkg/arr/sportarr"
	"github.com/autobrr/autobrr/pkg/arr/whisparr"

	"github.com/stretchr/testify/assert"
)

func TestInvalidHostErrorsDoNotContainSecrets(t *testing.T) {
	const host = "http://user:secret@localhost:bad/secret"

	errs := map[string][2]error{}
	{
		client := lidarr.New(lidarr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), lidarr.Release{})
		errs["lidarr"] = [2]error{testErr, pushErr}
	}
	{
		client := radarr.New(radarr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), radarr.ReleasePushRequest{})
		errs["radarr"] = [2]error{testErr, pushErr}
	}
	{
		client := readarr.New(readarr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), readarr.Release{})
		errs["readarr"] = [2]error{testErr, pushErr}
	}
	{
		client := sonarr.New(sonarr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), sonarr.ReleasePushRequest{})
		errs["sonarr"] = [2]error{testErr, pushErr}
	}
	{
		client := sportarr.New(sportarr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), sportarr.ReleasePushRequest{})
		errs["sportarr"] = [2]error{testErr, pushErr}
	}
	{
		client := whisparr.New(whisparr.Config{Hostname: host})
		_, testErr := client.Test(t.Context())
		_, pushErr := client.Push(t.Context(), whisparr.ReleasePushRequest{})
		errs["whisparr"] = [2]error{testErr, pushErr}
	}

	for name, clientErrs := range errs {
		t.Run(name, func(t *testing.T) {
			for _, err := range clientErrs {
				assert.ErrorContains(t, err, "could not parse url")
				assert.NotContains(t, err.Error(), "secret")
			}
		})
	}
}
