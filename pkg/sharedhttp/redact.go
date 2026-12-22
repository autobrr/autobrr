// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sharedhttp

import (
	"net/url"
	"strings"

	"github.com/autobrr/autobrr/pkg/errors"
)

// RedactURL reduces a url to its scheme and host. Passkeys and api keys can be anywhere in the
// path or query of a tracker or indexer url, so nothing after the host is kept.
func RedactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "REDACTED"
	}

	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

// RedactError redacts the url that net/http and net/url put in their errors. Use it for requests
// with a secret in the url, since errors are stored and sent with notifications.
func RedactError(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}

	inner := urlErr.Err
	if inner != nil {
		// these two quote a part of the url themselves
		switch msg := inner.Error(); {
		case strings.HasPrefix(msg, "invalid port"):
			// a password with a slash is read as the port
			inner = errors.New("invalid port")
		case strings.HasPrefix(msg, "failed to parse Location header"):
			inner = errors.New("invalid redirect location")
		}
	}

	return &url.Error{Op: urlErr.Op, URL: RedactURL(urlErr.URL), Err: inner}
}
