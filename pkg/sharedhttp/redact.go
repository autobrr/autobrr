// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sharedhttp

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/autobrr/autobrr/pkg/errors"
)

const redacted = "REDACTED"

var rxpURL = regexp.MustCompile(`(?:[a-zA-Z][a-zA-Z0-9+.-]*://|magnet:\?)[^\s"]+`)

// RedactError reduces every url in the message of err to its scheme and host, since passkeys and
// api keys can be anywhere after that. Use it before an error is stored or sent with notifications.
// The pattern stops at a space, so pass urls from feeds and announces as knownURLs, they are not
// always escaped.
func RedactError(err error, knownURLs ...string) error {
	if err == nil {
		return nil
	}

	msg := err.Error()

	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		if urlErr.Op == "parse" {
			// the reason can quote a part of the url, like a password with a slash that is read as the port
			msg = strings.ReplaceAll(msg, urlErr.Error(), "invalid url")
		} else if reason := urlErr.Err.Error(); strings.HasPrefix(reason, "failed to parse Location header") {
			// net/http quotes the location, which the pattern can't find when it is relative
			msg = strings.ReplaceAll(msg, reason, "invalid redirect location")
		}

		// covers hosts without a scheme, the pattern can't find those
		knownURLs = append(knownURLs, urlErr.URL)
	}

	// a dial error for a malformed host has the address as entered
	if addrErr, ok := errors.AsType[*net.AddrError](err); ok && strings.Contains(addrErr.Addr, "@") {
		msg = strings.ReplaceAll(msg, addrErr.Addr, redacted)
	}

	for _, knownURL := range knownURLs {
		if knownURL != "" {
			// url.Error quotes the url, which escapes any quotes in it
			msg = strings.ReplaceAll(msg, strconv.Quote(knownURL), strconv.Quote(redactURL(knownURL)))
			msg = strings.ReplaceAll(msg, knownURL, redactURL(knownURL))
		}
	}

	msg = rxpURL.ReplaceAllStringFunc(msg, func(match string) string {
		rawURL := strings.TrimRight(match, ":,;.)'")

		return redactURL(rawURL) + match[len(rawURL):]
	})

	if msg == err.Error() {
		return err
	}

	return &redactedError{msg: msg, err: err}
}

func redactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme == "" && u.Host == "") {
		return redacted
	}

	// a password like 123/abc is read as port and path, the real host comes after the @
	if u.Port() != "" && strings.Contains(u.Path+u.RawQuery+u.Fragment, "@") {
		return redacted
	}

	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }

func (e *redactedError) Unwrap() error { return e.err }
