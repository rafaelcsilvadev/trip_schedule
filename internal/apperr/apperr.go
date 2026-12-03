// Package apperr holds the typed errors shared by services and handlers.
package apperr

import "errors"

// Error kinds. Services wrap them with New to carry a code and message.
var (
	ErrBadRequest    = errors.New("bad request")
	ErrNotFound      = errors.New("not found")
	ErrUnprocessable = errors.New("unprocessable")
)

// Error is a kind with the machine code and message exposed to the client.
type Error struct {
	Kind    error
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Kind }

// New returns an error of the given kind (ErrBadRequest, ErrNotFound or
// ErrUnprocessable) with the code and message exposed to the client.
func New(kind error, code, message string) error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// ConflictError is a 409 with a code and, for allocation conflicts, the list of conflicts.
type ConflictError struct {
	Code      string
	Message   string
	Conflicts any
}

func (e *ConflictError) Error() string { return e.Message }
