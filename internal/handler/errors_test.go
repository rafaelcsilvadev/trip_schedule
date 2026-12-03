package handler_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/handler"
)

type body struct {
	Error struct {
		Code      string          `json:"code"`
		Message   string          `json:"message"`
		Conflicts json.RawMessage `json:"conflicts"`
	} `json:"error"`
}

func write(t *testing.T, err error) (*httptest.ResponseRecorder, body) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.WriteError(rec, err)
	var b body
	if e := json.Unmarshal(rec.Body.Bytes(), &b); e != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return rec, b
}

func TestWriteErrorMapsKindToStatus(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{"bad request", apperr.New(apperr.ErrBadRequest, "invalid_json", "bad body"), http.StatusBadRequest, "invalid_json", "bad body"},
		{"not found", apperr.New(apperr.ErrNotFound, "trip_not_found", "no trip"), http.StatusNotFound, "trip_not_found", "no trip"},
		{"unprocessable", apperr.New(apperr.ErrUnprocessable, "driver_not_found", "no driver"), http.StatusUnprocessableEntity, "driver_not_found", "no driver"},
		{"conflict", &apperr.ConflictError{Code: "trip_cancelled", Message: "trip is cancelled"}, http.StatusConflict, "trip_cancelled", "trip is cancelled"},
		{"wrapped sentinel", fmt.Errorf("ctx: %w", apperr.New(apperr.ErrNotFound, "garage_not_found", "no garage")), http.StatusNotFound, "garage_not_found", "no garage"},
		{"bare sentinel", apperr.ErrBadRequest, http.StatusBadRequest, "bad_request", "bad request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, b := write(t, tc.err)
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("content-type = %q, want application/json", ct)
			}
			if b.Error.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", b.Error.Code, tc.wantCode)
			}
			if b.Error.Message != tc.wantMsg {
				t.Errorf("message = %q, want %q", b.Error.Message, tc.wantMsg)
			}
		})
	}
}

func TestWriteErrorConflictListsConflicts(t *testing.T) {
	err := &apperr.ConflictError{
		Code:      "allocation_conflict",
		Message:   "allocation conflicts",
		Conflicts: []map[string]string{{"reason": "driver_overlap"}},
	}
	_, b := write(t, err)
	if got, want := string(b.Error.Conflicts), `[{"reason":"driver_overlap"}]`; got != want {
		t.Errorf("conflicts = %s, want %s", got, want)
	}
}

func TestWriteErrorUnknownIsInternalWithoutDetail(t *testing.T) {
	rec, b := write(t, errors.New("pq: password authentication failed for user admin"))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if b.Error.Message != "internal error" {
		t.Errorf("message = %q, want %q", b.Error.Message, "internal error")
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Errorf("body leaks error detail: %s", rec.Body.String())
	}
}
