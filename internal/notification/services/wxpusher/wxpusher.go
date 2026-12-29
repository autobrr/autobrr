package wxpusher

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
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
	Success json.RawMessage `json:"success"`
}

func (r result) accepted() bool {
	return r.Code == 1000 && (r.Success == nil || string(r.Success) == "true")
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
		if ctx.Err() != nil {
			return errors.Wrap(ctx.Err(), "WxPusher request interrupted")
		}
		return errors.New("WxPusher request failed")
	}
	defer resp.Body.Close()
	c.log.Trace().Int("status_code", resp.StatusCode).Msg("response status")
	if resp.StatusCode != http.StatusOK {
		return errors.New("WxPusher returned HTTP %d", resp.StatusCode)
	}

	// Error details may contain the token or recipient identifiers.
	const maxReply = 16 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(body) > maxReply {
		return errors.New("could not read WxPusher response")
	}
	var reply struct {
		result
		Data []result `json:"data"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return errors.New("invalid WxPusher response")
	}
	if !reply.accepted() {
		return errors.New("WxPusher rejected the notification (code %d)", reply.Code)
	}
	if len(reply.Data) != 1 || !reply.Data[0].accepted() {
		return errors.New("WxPusher did not confirm acceptance for the recipient")
	}
	return nil
}
