package plaid

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/httpclient"
)

// ErrNotConfigured is returned by every call when PLAID_CLIENT_ID or the
// secret for PLAID_ENV is empty, or PLAID_ENV is invalid.
var ErrNotConfigured = errors.New("plaid: client id or secret not set")

// invalidEnvError is ErrNotConfigured with a message naming PLAID_ENV, so the
// app never falls back to production on a typo.
type invalidEnvError struct{ env string }

func (e invalidEnvError) Error() string {
	return fmt.Sprintf("plaid: PLAID_ENV is %q, want %q or %q", e.env, Sandbox, Production)
}

func (invalidEnvError) Is(target error) bool { return target == ErrNotConfigured }

// Error is an error response from Plaid, such as ITEM_LOGIN_REQUIRED. Its
// message holds only Plaid's error fields, never tokens or request bodies.
type Error struct {
	Status         int    `json:"-"`
	Type           string `json:"error_type"`
	Code           string `json:"error_code"`
	Message        string `json:"error_message"`
	DisplayMessage string `json:"display_message"`
	RequestID      string `json:"request_id"`
}

func (e *Error) Error() string {
	text := "plaid:"
	for _, part := range []string{e.Type, e.Code} {
		if part != "" {
			text += " " + part
		}
	}
	if e.Status != 0 {
		text += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	if e.RequestID != "" {
		text += " (request id " + e.RequestID + ")"
	}

	return text
}

// CodeOrStatus returns the error's Plaid error_code, or "HTTP <status>" for a
// response that carried none, such as a proxy's error page.
func (e *Error) CodeOrStatus() string {
	if e.Code != "" {
		return e.Code
	}

	return fmt.Sprintf("HTTP %d", e.Status)
}

// IsCode reports whether err is a Plaid error with the given error_code.
func IsCode(err error, code string) bool {
	plaidErr, ok := errors.AsType[*Error](err)

	return ok && plaidErr.Code == code
}

// decodeError turns a non-2xx response into an *Error. A body that isn't a
// Plaid error, such as a proxy's HTML page, keeps only the status.
func decodeError(res *httpclient.Response) *Error {
	var plaidErr Error
	if err := json.Unmarshal(res.Body, &plaidErr); err != nil || plaidErr.Code == "" {
		plaidErr = Error{Message: http.StatusText(res.Status)}
	}
	plaidErr.Status = res.Status

	return &plaidErr
}
