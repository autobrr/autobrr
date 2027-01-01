// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package wxpusher

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/autobrr/autobrr/internal/meta"
	"github.com/autobrr/autobrr/pkg/errors"
	"github.com/autobrr/autobrr/pkg/sharedhttp"

	"github.com/rs/zerolog"
)

const endpoint = "https://wxpusher.zjiecode.com/api/send/message/simple-push"

// Client sends plain text notifications to one WxPusher Simple Push recipient.
type Client struct {
	log        zerolog.Logger
	token      string
	httpClient *http.Client
}

// NewSender creates a client for a personal Simple Push token.
func NewSender(log zerolog.Logger, token string) *Client {
	return &Client{
		log:   log.With().Str("sender", "wxpusher").Logger(),
		token: token,
		httpClient: &http.Client{
			Timeout:       10 * time.Second,
			Transport:     sharedhttp.Transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type pushRequest struct {
	Token       string `json:"spt"`
	Content     string `json:"content"`
	ContentType int    `json:"contentType"`
}

type result struct {
	Code    int             `json:"code"`
	Msg     string          `json:"msg"`
	Status  string          `json:"status"`
	Success json.RawMessage `json:"success"`
}

func (r result) accepted() bool {
	return r.Code == 1000 && (r.Success == nil || string(r.Success) == "true")
}

// WxPusher can echo the token back in its error messages.
func (c *Client) redact(message string) string {
	return strings.ReplaceAll(message, c.token, "<redacted>")
}

// SendMessage checks both the request and the individual recipient result.
func (c *Client) SendMessage(ctx context.Context, content string) error {
	data, err := json.Marshal(pushRequest{Token: c.token, Content: content, ContentType: 1})
	if err != nil {
		return errors.Wrap(err, "could not encode WxPusher notification")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return errors.Wrap(err, "could not create WxPusher request")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", meta.GetUserAgent())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return errors.Wrap(sharedhttp.RedactError(err, c.token), "could not send WxPusher request")
	}
	defer resp.Body.Close()
	c.log.Trace().Int("status_code", resp.StatusCode).Msg("response status")
	if resp.StatusCode != http.StatusOK {
		return errors.New("WxPusher returned HTTP %d", resp.StatusCode)
	}

	const maxReply = 16 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil {
		return errors.Wrap(sharedhttp.RedactError(err, c.token), "could not read WxPusher response")
	}
	if len(body) > maxReply {
		return errors.New("WxPusher response is larger than %d bytes", maxReply)
	}
	var reply struct {
		result
		Data []result `json:"data"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return errors.Wrap(err, "could not decode WxPusher response")
	}
	if !reply.accepted() {
		return errors.New("WxPusher rejected the notification: %s code: %d", c.redact(reply.Msg), reply.Code)
	}
	if len(reply.Data) != 1 {
		return errors.New("WxPusher returned %d recipient results, expected 1", len(reply.Data))
	}
	if recipient := reply.Data[0]; !recipient.accepted() {
		return errors.New("WxPusher rejected the recipient: %s code: %d", c.redact(recipient.Status), recipient.Code)
	}

	return nil
}
