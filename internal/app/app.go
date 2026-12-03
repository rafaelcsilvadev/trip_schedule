// Package app wires the HTTP route table.
package app

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"trip_schedule/internal/handler"
	"trip_schedule/internal/repository"
	"trip_schedule/internal/service"
)

// NewMux builds the route table. Feature handlers register here as they land.
func NewMux(pool *pgxpool.Pool, minRest time.Duration) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler.NewSync(service.NewSync(service.NewPgSyncStore(pool))).Register(mux)
	handler.NewAllocate(service.NewAllocate(service.NewPgAllocateStore(pool), minRest)).Register(mux)
	handler.NewCancel(service.NewCancel(service.NewPgCancelStore(pool))).Register(mux)
	handler.NewSchedule(service.NewSchedule(repository.NewSchedule(pool))).Register(mux)
	handler.NewExport(service.NewExport(repository.NewSchedule(pool), time.Now)).Register(mux)
	return mux
}
