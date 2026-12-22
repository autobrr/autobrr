// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nzbget

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/autobrr/autobrr/internal/meta"
	"github.com/autobrr/autobrr/pkg/errors"
	"github.com/autobrr/autobrr/pkg/sharedhttp"

	"github.com/rs/zerolog"
)

type Client struct {
	host     string
	username string
	password string

	log zerolog.Logger

	http      *http.Client
	userAgent string
}

type Options struct {
	Host     string
	Username string
	Password string

	TLSSkipVerify bool

	Log zerolog.Logger
}

func New(opts Options) *Client {
	transport := sharedhttp.Transport
	if opts.TLSSkipVerify {
		transport = sharedhttp.TransportTLSInsecure
	}

	return &Client{
		host:     opts.Host,
		username: opts.Username,
		password: opts.Password,
		log:      opts.Log,
		http: &http.Client{
			Timeout:   time.Second * 60,
			Transport: transport,
		},
		userAgent: meta.GetUserAgent(),
	}
}

type rpcRequest struct {
	Method string `json:"method"`
	Params []any  `json:"params"`
	ID     int    `json:"id"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *Client) call(ctx context.Context, method string, params []any, result any) error {
	body, err := json.Marshal(rpcRequest{
		Method: method,
		Params: params,
		ID:     1,
	})
	if err != nil {
		return errors.Wrap(err, "could not marshal rpc request")
	}

	endpoint, err := url.JoinPath(c.host, "/jsonrpc")
	if err != nil {
		return errors.Wrap(sharedhttp.RedactError(err), "could not build nzbget endpoint url")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.Wrap(sharedhttp.RedactError(err), "could not build request")
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	if c.username != "" || c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return errors.Wrap(sharedhttp.RedactError(err), "could not make request to nzbget")
	}
	defer sharedhttp.DrainAndClose(res)

	if res.StatusCode != http.StatusOK {
		return errors.New("nzbget returned status %d", res.StatusCode)
	}

	var rpcResp rpcResponse
	if err := json.NewDecoder(res.Body).Decode(&rpcResp); err != nil {
		return errors.Wrap(err, "could not decode rpc response")
	}

	if rpcResp.Error != nil {
		return errors.New("nzbget rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	if result != nil {
		if err := json.Unmarshal(rpcResp.Result, result); err != nil {
			return errors.Wrap(err, "could not unmarshal rpc result")
		}
	}

	return nil
}

func (c *Client) Version(ctx context.Context) (string, error) {
	var version string
	if err := c.call(ctx, "version", nil, &version); err != nil {
		return "", err
	}
	return version, nil
}

type AddNzbRequest struct {
	URL      string
	Category string
}

type AddNzbResponse struct {
	NzbID int
}

func (c *Client) AddFromURL(ctx context.Context, r AddNzbRequest) (*AddNzbResponse, error) {
	// NZBGet append params: Filename, URL, Category, Priority, AddToTop,
	// AddPaused, DupeKey, DupeScore, DupeMode, PPParameters
	params := []any{
		"",         // Filename
		r.URL,      // URL
		r.Category, // Category
		0,          // Priority
		false,      // AddToTop
		false,      // AddPaused
		"",         // DupeKey
		0,          // DupeScore
		"SCORE",    // DupeMode
		[]string{}, // PPParameters
	}

	var nzbID int
	if err := c.call(ctx, "append", params, &nzbID); err != nil {
		return nil, errors.Wrap(err, "could not add nzb to nzbget")
	}

	if nzbID <= 0 {
		return nil, errors.New("nzbget returned invalid nzb id: %d", nzbID)
	}

	return &AddNzbResponse{NzbID: nzbID}, nil
}
