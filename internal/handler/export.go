package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Exporter builds the fixed-width file of a garage's day.
type Exporter interface {
	File(ctx context.Context, garageCode, date string) (string, error)
}

// Export serves GET /garages/{code}/export.
type Export struct{ svc Exporter }

// NewExport returns the export handler backed by svc.
func NewExport(svc Exporter) *Export { return &Export{svc: svc} }

// Register adds the export route to mux.
func (h *Export) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /garages/{code}/export", h.get)
}

func (h *Export) get(w http.ResponseWriter, r *http.Request) {
	code, date := r.PathValue("code"), r.URL.Query().Get("date")
	file, err := h.svc.File(r.Context(), code, date)
	if err != nil {
		WriteError(w, err)
		return
	}
	// The service accepted date, so it is a valid YYYY-MM-DD.
	name := fmt.Sprintf("%s_%s.txt", code, strings.ReplaceAll(date, "-", ""))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(file))
}
