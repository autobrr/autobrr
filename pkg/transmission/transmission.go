// Copyright (c) 2021-2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package transmission

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/autobrr/autobrr/pkg/errors"
	"github.com/autobrr/autobrr/pkg/sharedhttp"

	"github.com/hekmon/transmissionrpc/v3"
)

type Config struct {
	UserAgent     string
	CustomClient  *http.Client
	Username      string
	Password      string
	TLSSkipVerify bool
	Timeout       time.Duration
}

const sessionIDHeader = "X-Transmission-Session-Id"

// Client adds the RPC arguments transmissionrpc does not support.
type Client struct {
	*transmissionrpc.Client

	endpoint  string
	userAgent string
	http      *http.Client
}

func New(endpoint *url.URL, cfg *Config) (*Client, error) {
	httpClient := &http.Client{
		Transport: &customTransport{
			Username:      cfg.Username,
			Password:      cfg.Password,
			TLSSkipVerify: cfg.TLSSkipVerify,
		},
		Timeout: time.Second * 60,
	}

	client, err := transmissionrpc.New(endpoint, &transmissionrpc.Config{
		CustomClient: httpClient,
		UserAgent:    cfg.UserAgent,
	})
	if err != nil {
		return nil, err
	}

	return &Client{
		Client:    client,
		endpoint:  endpoint.String(),
		userAgent: cfg.UserAgent,
		http:      httpClient,
	}, nil
}

// SetSequentialDownload makes a torrent download its pieces in order.
// It needs Transmission 4.1, older versions ignore the argument and still report success.
func (c *Client) SetSequentialDownload(ctx context.Context, id int64) error {
	body, err := json.Marshal(map[string]any{
		"method": "torrent-set",
		"arguments": map[string]any{
			"ids":                 []int64{id},
			"sequential_download": true,
		},
	})
	if err != nil {
		return errors.Wrap(err, "could not marshal request")
	}

	res, err := c.post(ctx, body, "")
	if err != nil {
		return err
	}

	// Transmission hands out the session id it requires in the 409 response
	if res.StatusCode == http.StatusConflict {
		sharedhttp.DrainAndClose(res)

		if res, err = c.post(ctx, body, res.Header.Get(sessionIDHeader)); err != nil {
			return err
		}
	}
	defer sharedhttp.DrainAndClose(res)

	if res.StatusCode != http.StatusOK {
		return errors.New("unexpected status code: %d", res.StatusCode)
	}

	var answer struct {
		Result string `json:"result"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		return errors.Wrap(err, "could not decode response")
	}

	if answer.Result != "success" {
		return errors.New("torrent-set failed: %s", answer.Result)
	}

	return nil
}

func (c *Client) post(ctx context.Context, body []byte, sessionID string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.Wrap(err, "could not create request")
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set(sessionIDHeader, sessionID)

	res, err := c.http.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "could not execute request")
	}

	return res, nil
}

type customTransport struct {
	Username      string
	Password      string
	TLSSkipVerify bool
}

func (t *customTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	transport := sharedhttp.Transport
	if t.TLSSkipVerify {
		transport = sharedhttp.TransportTLSInsecure
	}

	r := req.Clone(req.Context())

	if t.Username != "" && t.Password != "" {
		r.SetBasicAuth(t.Username, t.Password)
	}

	return transport.RoundTrip(r)
}
