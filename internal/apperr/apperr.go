// Package apperr defines the CLI's typed errors. Each error carries a stable
// machine-readable code and a process exit code; both are part of the agent
// contract documented in PLAN.md and must not change casually.
package apperr

import (
	"errors"
	"fmt"
)

// Process exit codes.
const (
	ExitOK           = 0
	ExitError        = 1
	ExitUsage        = 2
	ExitAuthRequired = 3
	ExitNotFound     = 4
	ExitAmbiguous    = 5
	ExitUnavailable  = 6
)

// Error codes (the "code" field of the JSON error envelope).
const (
	CodeError         = "error"
	CodeUsage         = "usage"
	CodeConfigMissing = "config_missing"
	CodeConfigInvalid = "config_invalid"
	CodeAuthRequired  = "auth_required"
	CodeNotFound      = "not_found"
	CodeAmbiguous     = "ambiguous"
	CodeUnavailable   = "unavailable"
)

var exitByCode = map[string]int{
	CodeError:         ExitError,
	CodeUsage:         ExitUsage,
	CodeConfigMissing: ExitError,
	CodeConfigInvalid: ExitError,
	CodeAuthRequired:  ExitAuthRequired,
	CodeNotFound:      ExitNotFound,
	CodeAmbiguous:     ExitAmbiguous,
	CodeUnavailable:   ExitUnavailable,
}

// Error is an error with a stable code.
type Error struct {
	Code    string
	Message string
	Err     error // optional underlying cause
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

// Exit returns the process exit code for this error.
func (e *Error) Exit() int {
	if c, ok := exitByCode[e.Code]; ok {
		return c
	}
	return ExitError
}

// New returns an Error with the given code and formatted message.
func New(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap returns an Error with the given code and message wrapping err.
func Wrap(code string, err error, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...), Err: err}
}

// From converts any error into an *Error, defaulting to CodeError.
func From(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeError, Message: err.Error()}
}

// AuthRequired is the standard "not logged in" error.
func AuthRequired(cause error) *Error {
	return &Error{Code: CodeAuthRequired, Message: "not logged in or session expired; run `todo login`", Err: cause}
}
