package repository

import (
	"context"
	"fmt"
	"time"

	"trip_schedule/internal/domain"
)

// LoadRefData reads the garages and terminal zones a sync batch is validated against.
func LoadRefData(ctx context.Context, db DBTX) (domain.RefData, error) {
	ref := domain.RefData{Garages: map[string]bool{}, Terminals: map[string]*time.Location{}}

	rows, err := db.Query(ctx, `SELECT code FROM garages`)
	if err != nil {
		return ref, fmt.Errorf("query garages: %w", err)
	}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return ref, fmt.Errorf("scan garage: %w", err)
		}
		ref.Garages[code] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ref, fmt.Errorf("read garages: %w", err)
	}

	rows, err = db.Query(ctx, `SELECT code, tz FROM terminals`)
	if err != nil {
		return ref, fmt.Errorf("query terminals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code, tz string
		if err := rows.Scan(&code, &tz); err != nil {
			return ref, fmt.Errorf("scan terminal: %w", err)
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return ref, fmt.Errorf("terminal %s zone %q: %w", code, tz, err)
		}
		ref.Terminals[code] = loc
	}
	if err := rows.Err(); err != nil {
		return ref, fmt.Errorf("read terminals: %w", err)
	}
	return ref, nil
}
