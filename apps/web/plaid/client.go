// Package plaid is a small client for the Plaid API endpoints the app uses,
// built on Laravel's HTTP client so tests fake it with httpclienttest.
package plaid

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/httpclient"
)

const (
	Sandbox    = "sandbox"
	Production = "production"
)

var hosts = map[string]string{
	Sandbox:    "https://sandbox.plaid.com",
	Production: "https://production.plaid.com",
}

// Config holds the Plaid settings read from the environment. Env is
// "sandbox" (also when empty) or "production", and picks which secret is
// sent.
type Config struct {
	Env              string
	ClientID         string
	SandboxSecret    string
	ProductionSecret string
	WebhookURL       string
}

// Client calls the Plaid API. It holds no per-request state, so one Client
// is shared by every request, job and command.
type Client struct {
	env        string
	webhookURL string
	http       *httpclient.Client
	// err is why the client can't send requests, reported at call time so the
	// app still boots without Plaid credentials.
	err error

	webhookKeys webhookKeys
}

// NewClient returns a client for cfg. Missing or invalid settings don't fail
// here: every call returns an error wrapping ErrNotConfigured instead.
func NewClient(cfg Config) *Client {
	env := cfg.Env
	if env == "" {
		env = Sandbox
	}
	host, ok := hosts[env]
	if !ok {
		return &Client{err: invalidEnvError{env: env}}
	}

	secret := cfg.SandboxSecret
	if env == Production {
		secret = cfg.ProductionSecret
	}
	c := &Client{env: env, webhookURL: cfg.WebhookURL}
	if cfg.ClientID == "" || secret == "" {
		c.err = ErrNotConfigured
		return c
	}

	// Retry is limited to failures that may pass on a second try. Plaid's own
	// 4xx errors (ITEM_LOGIN_REQUIRED and friends) never change on retry.
	c.http = httpclient.BaseURL(host).
		Headers(map[string]string{
			"PLAID-CLIENT-ID": cfg.ClientID,
			"PLAID-SECRET":    secret,
			"Plaid-Version":   "2020-09-14",
		}).
		AcceptJSON().
		Timeout(30*time.Second).
		Retry(2, 500*time.Millisecond).
		RetryWhen(retryable)

	return c
}

// Env returns "sandbox" or "production", or "" when PLAID_ENV is invalid.
func (c *Client) Env() string {
	return c.env
}

func retryable(err error, _ int) bool {
	if _, ok := errors.AsType[*httpclient.ConnectionError](err); ok {
		return true
	}
	status, ok := errors.AsType[*httpclient.StatusError](err)

	return ok && (status.Response.Status == http.StatusTooManyRequests || status.Response.ServerError())
}

// post sends body as JSON to path and decodes a 2xx response into out. A
// non-2xx response becomes an *Error. Errors never carry the request or
// response body, which hold access tokens.
func (c *Client) post(ctx context.Context, path string, body, out any) error {
	if c.err != nil {
		return c.err
	}

	res, err := c.http.JSON(body).Post(ctx, path)
	if status, ok := errors.AsType[*httpclient.StatusError](err); ok {
		return decodeError(status.Response)
	}
	if err != nil {
		return fmt.Errorf("plaid: %s: %w", path, err)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return fmt.Errorf("plaid: %s: the response can't be decoded: %w", path, err)
	}

	return nil
}
