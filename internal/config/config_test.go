package config_test

import (
	"testing"
	"time"

	"trip_schedule/internal/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad(t *testing.T) {
	const dsn = "postgres://u:p@h:5432/db"

	tests := []struct {
		name     string
		env      map[string]string
		wantErr  bool
		wantRest time.Duration
		wantPort string
	}{
		{"defaults rest to 8h and port to 8080", map[string]string{"DATABASE_URL": dsn}, false, 8 * time.Hour, "8080"},
		{"reads MIN_REST_HOURS", map[string]string{"DATABASE_URL": dsn, "MIN_REST_HOURS": "12"}, false, 12 * time.Hour, "8080"},
		{"reads PORT", map[string]string{"DATABASE_URL": dsn, "PORT": "9000"}, false, 8 * time.Hour, "9000"},
		{"non-numeric MIN_REST_HOURS fails", map[string]string{"DATABASE_URL": dsn, "MIN_REST_HOURS": "abc"}, true, 0, ""},
		{"fractional MIN_REST_HOURS fails", map[string]string{"DATABASE_URL": dsn, "MIN_REST_HOURS": "7.5"}, true, 0, ""},
		{"negative MIN_REST_HOURS fails", map[string]string{"DATABASE_URL": dsn, "MIN_REST_HOURS": "-1"}, true, 0, ""},
		{"missing DATABASE_URL fails", map[string]string{}, true, 0, ""},
		{"non-numeric PORT fails", map[string]string{"DATABASE_URL": dsn, "PORT": "http"}, true, 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Load(env(tc.env))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got config %+v", cfg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.DatabaseURL != dsn {
				t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, dsn)
			}
			if cfg.MinRest != tc.wantRest {
				t.Errorf("MinRest = %v, want %v", cfg.MinRest, tc.wantRest)
			}
			if cfg.Port != tc.wantPort {
				t.Errorf("Port = %q, want %q", cfg.Port, tc.wantPort)
			}
		})
	}
}
