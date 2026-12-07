// Package contract holds what the core, the modules, the CLI and the ui module's API share: service interfaces, the
// data they return and their errors. Everything here is plain data with JSON tags and no formatting; the CLI's
// --json output and the API's responses are these values serialized as they are, so both speak the same shapes.
package contract

import (
	"errors"
	"fmt"
)

// Code classifies an [Error] for scripts, agents and the API's HTTP status.
type Code string

const (
	// Invalid means the request or a template is wrong; fixing the input fixes it.
	Invalid Code = "invalid"
	// NotFound means a named workspace, template, service or resource does not exist.
	NotFound Code = "not_found"
	// Conflict means the current state refuses the request: uncommitted work, a name already taken, a workspace
	// still using a shared instance.
	Conflict Code = "conflict"
	// Unavailable means something localspace depends on is down: the container engine, a git remote, a plugin.
	Unavailable Code = "unavailable"
)

// Error is a failure the CLI and the API report the same way: a stable code to branch on and a message for people.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	cause   error
}

// Errorf returns an [Error] with code and a message formatted as [fmt.Errorf] does; an error wrapped with %w stays
// reachable through [errors.Is] and [errors.As].
func Errorf(code Code, format string, args ...any) *Error {
	err := fmt.Errorf(format, args...)

	return &Error{Code: code, Message: err.Error(), cause: errors.Unwrap(err)}
}

func (e *Error) Error() string { return e.Message }

// ErrorCode is how the kernel's CLI finds the code without depending on this package.
func (e *Error) ErrorCode() string { return string(e.Code) }

func (e *Error) Unwrap() error { return e.cause }

// Forceable marks err as a refusal that the same request with force overrides: unsaved work that force deletes, or a
// workspace that others use, which force stops anyway. A client offers force only after such a refusal. Force skips
// every check of the kind at once, so after any other refusal it would also skip one the user was never shown.
func Forceable(err error) error {
	return forceable{err}
}

// IsForceable reports whether force overrides err; see [Forceable].
func IsForceable(err error) bool {
	_, ok := errors.AsType[forceable](err)

	return ok
}

type forceable struct{ error }

func (f forceable) Unwrap() error { return f.error }
