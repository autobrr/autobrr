package wxpusher

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendMessage(t *testing.T) {
	t.Parallel()
	const accepted = `{"code":1000,"success":true,"data":[{"code":1000}]}`
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"accepted", 200, accepted, ""},
		{"redirect", 307, accepted, "HTTP 307"},
		{"rate limit", 429, "SPT_example", "HTTP 429"},
		{"invalid response", 200, "SPT_example", "invalid WxPusher response"},
		{"oversized", 200, accepted + strings.Repeat(" ", 16<<10), "could not read"},
		{"request rejected", 200, `{"code":1001,"msg":"SPT_example"}`, "rejected"},
		{"unsuccessful", 200, `{"code":1000,"success":false,"data":[{"code":1000}]}`, "rejected"},
		{"missing recipient", 200, `{"code":1000,"data":[]}`, "recipient"},
		{"multiple recipients", 200, `{"code":1000,"data":[{"code":1000},{"code":1000}]}`, "recipient"},
		{"recipient failed", 200, `{"code":1000,"data":[{"code":1001,"msg":"SPT_example"}]}`, "recipient"},
		{"recipient unsuccessful", 200, `{"code":1000,"data":[{"code":1000,"success":false}]}`, "recipient"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			client := NewSender(zerolog.New(&logs), "SPT_example")
			calls := 0
			client.httpClient.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, http.MethodPost, req.Method)
				require.Equal(t, "https://wxpusher.zjiecode.com/api/send/message/simple-push", req.URL.String())
				require.Contains(t, req.Header.Get("Content-Type"), "application/json")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				require.JSONEq(t, `{"spt":"SPT_example","content":"autobrr: Test","contentType":1}`, string(body))
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			err := client.SendMessage(t.Context(), "autobrr: Test")
			require.Equal(t, 1, calls)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.NotContains(t, err.Error(), "SPT_example")
			} else {
				require.NoError(t, err)
			}
			require.NotContains(t, logs.String(), "SPT_example")
		})
	}
}

func TestSendMessageTransportFailure(t *testing.T) {
	t.Parallel()
	client := NewSender(zerolog.Nop(), "SPT_example")
	client.httpClient.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		if err := req.Context().Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("SPT_example")
	})
	require.EqualError(t, client.SendMessage(t.Context(), "test"), "WxPusher request failed")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, client.SendMessage(ctx, "test"), context.Canceled)
}
