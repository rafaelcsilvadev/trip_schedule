// Package handler decodes HTTP requests, calls services and maps errors to responses.
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Error kinds. Services wrap them with NewError to carry a code and message.
var (
	ErrBadRequest    = errors.New("bad request")
	ErrNotFound      = errors.New("not found")
	ErrUnprocessable = errors.New("unprocessable")
)

// kindError is a kind sentinel with the machine code and message sent to the client.
type kindError struct {
	kind    error
	code    string
	message string
}

func (e *kindError) Error() string { return e.message }
func (e *kindError) Unwrap() error { return e.kind }

// NewError returns an error of the given kind (ErrBadRequest, ErrNotFound or
// ErrUnprocessable) with the code and message exposed to the client.
func NewError(kind error, code, message string) error {
	return &kindError{kind: kind, code: code, message: message}
}

// ConflictError is a 409 with a code and, for allocation conflicts, the list of conflicts.
type ConflictError struct {
	Code      string
	Message   string
	Conflicts any
}

func (e *ConflictError) Error() string { return e.Message }

type errorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Conflicts any    `json:"conflicts,omitempty"`
}

// WriteError writes err as a JSON error response. Unknown errors are logged
// and answered as 500 "internal error" without detail.
func WriteError(w http.ResponseWriter, err error) {
	status, body := classify(err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]errorBody{"error": body})
}

func classify(err error) (int, errorBody) {
	var conflict *ConflictError
	if errors.As(err, &conflict) {
		return http.StatusConflict, errorBody{Code: conflict.Code, Message: conflict.Message, Conflicts: conflict.Conflicts}
	}

	var ke *kindError
	code, message := "", ""
	if errors.As(err, &ke) {
		code, message = ke.code, ke.message
	}
	fill := func(defCode, defMessage string) errorBody {
		if code == "" {
			code = defCode
		}
		if message == "" {
			message = defMessage
		}
		return errorBody{Code: code, Message: message}
	}

	switch {
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest, fill("bad_request", "bad request")
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, fill("not_found", "not found")
	case errors.Is(err, ErrUnprocessable):
		return http.StatusUnprocessableEntity, fill("unprocessable", "unprocessable")
	}

	slog.Error("unhandled error", "err", err)
	return http.StatusInternalServerError, errorBody{Code: "internal_error", Message: "internal error"}
}
