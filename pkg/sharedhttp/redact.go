// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package sharedhttp

import (
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/autobrr/autobrr/pkg/errors"
)

// RedactURL reduces a url to its scheme and host. Passkeys and api keys can be anywhere in the
// path or query of a tracker or indexer url, so nothing after the host is kept.
func RedactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme == "" && u.Host == "") {
		return "REDACTED"
	}

	// a password like 123/abc is read as port and path, the real host comes after the @
	if u.Port() != "" && strings.Contains(u.Path+u.RawQuery+u.Fragment, "@") {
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
		// these quote a part of the url themselves
		switch msg := inner.Error(); {
		case strings.HasPrefix(msg, "invalid port"):
			// a password with a slash is read as the port
			inner = errors.New("invalid port")
		case strings.HasPrefix(msg, "invalid host"):
			inner = errors.New("invalid host")
		case strings.HasPrefix(msg, "failed to parse Location header"):
			inner = errors.New("invalid redirect location")
		}
	}

	return &url.Error{Op: urlErr.Op, URL: RedactURL(urlErr.URL), Err: inner}
}

var urlPattern = regexp.MustCompile(`(?:[a-zA-Z][a-zA-Z0-9+.-]*://|magnet:\?)[^\s"]+`)

// RedactMessage redacts every url in the message of err and keeps the rest of the message. Use it
// for errors from libraries that put urls in the message themselves. The pattern stops at a space, so
// pass urls that come from a feed or announce as knownURLs, their names are not always escaped.
func RedactMessage(err error, knownURLs ...string) error {
	if err == nil {
		return nil
	}

	msg := err.Error()

	// covers hosts without a scheme and the parts that net/url quotes, the pattern can't find those
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		msg = strings.ReplaceAll(msg, urlErr.Error(), RedactError(urlErr).Error())
	}

	// a dial error for a malformed host has the address as entered
	if addrErr, ok := errors.AsType[*net.AddrError](err); ok && strings.Contains(addrErr.Addr, "@") {
		msg = strings.ReplaceAll(msg, addrErr.Addr, "REDACTED")
	}

	for _, knownURL := range knownURLs {
		if knownURL != "" {
			msg = strings.ReplaceAll(msg, knownURL, RedactURL(knownURL))
		}
	}

	msg = urlPattern.ReplaceAllStringFunc(msg, func(match string) string {
		rawURL := strings.TrimRight(match, ":,;.)'")
		return RedactURL(rawURL) + match[len(rawURL):]
	})

	if msg == err.Error() {
		return err
	}

	return &redactedError{msg: msg, err: err}
}

type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }

func (e *redactedError) Unwrap() error { return e.err }
