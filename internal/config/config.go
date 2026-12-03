// Package config loads the service settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	defaultPort         = "8080"
	defaultMinRestHours = 8
)

// Config holds the validated service settings.
type Config struct {
	DatabaseURL string
	Port        string
	MinRest     time.Duration
}

// Load reads the settings through getenv (os.Getenv in production).
// It fails when DATABASE_URL is missing or PORT/MIN_REST_HOURS are invalid.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL: getenv("DATABASE_URL"),
		Port:        getenv("PORT"),
		MinRest:     defaultMinRestHours * time.Hour,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	if cfg.Port == "" {
		cfg.Port = defaultPort
	} else if n, err := strconv.Atoi(cfg.Port); err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("PORT %q is not a valid port", cfg.Port)
	}

	if v := getenv("MIN_REST_HOURS"); v != "" {
		hours, err := strconv.Atoi(v)
		if err != nil || hours < 0 {
			return Config{}, fmt.Errorf("MIN_REST_HOURS %q must be a non-negative integer", v)
		}
		cfg.MinRest = time.Duration(hours) * time.Hour
	}

	return cfg, nil
}
