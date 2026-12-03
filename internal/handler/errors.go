// Package handler decodes HTTP requests, calls services and maps errors to responses.
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"trip_schedule/internal/apperr"
)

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
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		return http.StatusConflict, errorBody{Code: conflict.Code, Message: conflict.Message, Conflicts: conflict.Conflicts}
	}

	var ke *apperr.Error
	code, message := "", ""
	if errors.As(err, &ke) {
		code, message = ke.Code, ke.Message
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
	case errors.Is(err, apperr.ErrBadRequest):
		return http.StatusBadRequest, fill("bad_request", "bad request")
	case errors.Is(err, apperr.ErrNotFound):
		return http.StatusNotFound, fill("not_found", "not found")
	case errors.Is(err, apperr.ErrUnprocessable):
		return http.StatusUnprocessableEntity, fill("unprocessable", "unprocessable")
	}

	slog.Error("unhandled error", "err", err)
	return http.StatusInternalServerError, errorBody{Code: "internal_error", Message: "internal error"}
}
