// Package graph is a small Microsoft Graph client covering what todo needs.
package graph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

// DefaultBaseURL is the Graph v1.0 endpoint.
const DefaultBaseURL = "https://graph.microsoft.com/v1.0"

// TokenSource supplies bearer tokens.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client calls Microsoft Graph.
type Client struct {
	BaseURL    string
	HTTP       *http.Client
	Tokens     TokenSource
	MaxRetries int           // retries for 429/5xx; default 3
	MaxBackoff time.Duration // cap on any single wait; default 30s
	sleep      func(ctx context.Context, d time.Duration) error
}

// New returns a Client with sensible defaults.
func New(tokens TokenSource) *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		HTTP:       &http.Client{Timeout: 30 * time.Second},
		Tokens:     tokens,
		MaxRetries: 3,
		MaxBackoff: 30 * time.Second,
	}
}

type graphErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// do sends a request and decodes a JSON response into out (if non-nil).
// path is relative to BaseURL, or an absolute URL (for @odata.nextLink).
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return apperr.Wrap(apperr.CodeError, err, "encoding request")
		}
	}
	url := path
	if len(path) == 0 || path[0] == '/' {
		url = c.BaseURL + path
	}

	// POST isn't idempotent: a 5xx or dropped connection may hide a request
	// that succeeded, and retrying would create a duplicate. Only 429 (which
	// guarantees nothing happened) is retried for POST.
	idempotent := method != http.MethodPost

	for attempt := 0; ; attempt++ {
		token, err := c.Tokens.Token(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
		if err != nil {
			return apperr.Wrap(apperr.CodeError, err, "building request")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.HTTP.Do(req)
		if err != nil {
			var netErr net.Error
			if idempotent && errors.As(err, &netErr) && attempt < c.MaxRetries && ctx.Err() == nil {
				if err := c.wait(ctx, backoff(attempt)); err != nil {
					return err
				}
				continue
			}
			return apperr.Wrap(apperr.CodeUnavailable, err, "cannot reach Microsoft Graph")
		}
		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return apperr.Wrap(apperr.CodeUnavailable, readErr, "reading Graph response")
		}

		if (resp.StatusCode == http.StatusTooManyRequests || idempotent && retryable(resp.StatusCode)) && attempt < c.MaxRetries {
			if err := c.wait(ctx, retryAfter(resp, attempt)); err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return statusError(resp.StatusCode, data)
		}
		if out != nil && len(data) > 0 {
			if err := json.Unmarshal(data, out); err != nil {
				return apperr.Wrap(apperr.CodeError, err, "decoding Graph response")
			}
		}
		return nil
	}
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout || status == http.StatusBadGateway
}

func backoff(attempt int) time.Duration {
	return time.Duration(1<<attempt) * time.Second // 1s, 2s, 4s...
}

func retryAfter(resp *http.Response, attempt int) time.Duration {
	if s := resp.Header.Get("Retry-After"); s != "" {
		if secs, err := strconv.Atoi(s); err == nil && secs >= 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return backoff(attempt)
}

func (c *Client) wait(ctx context.Context, d time.Duration) error {
	if c.MaxBackoff > 0 && d > c.MaxBackoff {
		d = c.MaxBackoff
	}
	if c.sleep != nil {
		return c.sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func statusError(status int, body []byte) error {
	var ge graphErrorBody
	_ = json.Unmarshal(body, &ge)
	msg := ge.Error.Message
	if msg == "" {
		msg = http.StatusText(status)
	}
	detail := fmt.Errorf("graph %d %s: %s", status, ge.Error.Code, msg)
	switch {
	case status == http.StatusUnauthorized:
		return apperr.AuthRequired(detail)
	case status == http.StatusForbidden:
		return apperr.Wrap(apperr.CodeError, detail, "access denied (check the app registration's API permissions)")
	case status == http.StatusNotFound:
		return apperr.Wrap(apperr.CodeNotFound, detail, "not found")
	case retryable(status) || status >= 500:
		return apperr.Wrap(apperr.CodeUnavailable, detail, "Microsoft Graph unavailable")
	default:
		return apperr.Wrap(apperr.CodeError, detail, "request failed")
	}
}
