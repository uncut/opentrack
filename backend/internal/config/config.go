package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// devAdminKey is the throwaway key used for local development. It must never
// authenticate admin requests on a real deployment, so Validate refuses to
// start with it unless DevMode is on.
const devAdminKey = "dev-admin-key"

type Config struct {
	DatabaseURL     string
	AdminAPIKey     string
	Port            string
	TrackerHubURL   string
	RefreshInterval time.Duration
	RequestTimeout  time.Duration
	RefreshWorkers  int
	FailFastRefresh bool
	DevMode         bool
}

func Load() Config {
	return Config{
		DatabaseURL:     getenv("DATABASE_URL", "postgres://tracker:tracker@postgres:5432/tracker?sslmode=disable"),
		AdminAPIKey:     os.Getenv("ADMIN_API_KEY"),
		Port:            getenv("PORT", "8080"),
		TrackerHubURL:   getenv("TRACKERHUB_URL", "https://docs.google.com/spreadsheets/d/1Z8aANbxXbnUGoZPRvJfWL3gz6jrzPPrwVt3d0c1iJ_4/edit?gid=1884837542#gid=1884837542"),
		RefreshInterval: durationEnv("REFRESH_INTERVAL", time.Hour),
		RequestTimeout:  durationEnv("REQUEST_TIMEOUT", 60*time.Second),
		RefreshWorkers:  intEnv("REFRESH_WORKERS", 8),
		FailFastRefresh: boolEnv("FAIL_FAST_REFRESH", false),
		DevMode:         boolEnv("DEV_MODE", false),
	}
}

// Validate enforces fail-closed startup checks. It returns a fatal error for
// misconfigurations that must block boot, plus a list of non-fatal warnings to
// surface in logs. Set DEV_MODE=true to relax the production-only checks for
// local development.
func (c Config) Validate() (warnings []string, err error) {
	switch {
	case c.AdminAPIKey == "":
		return nil, fmt.Errorf("ADMIN_API_KEY must be set (admin endpoints are disabled without it)")
	case c.AdminAPIKey == devAdminKey && !c.DevMode:
		return nil, fmt.Errorf("ADMIN_API_KEY is the well-known dev key; set a real key or run with DEV_MODE=true")
	}

	if !c.DevMode {
		if strings.Contains(c.DatabaseURL, "tracker:tracker@") {
			warnings = append(warnings, "DATABASE_URL uses the default tracker:tracker credentials — set a strong password")
		}
		if strings.Contains(c.DatabaseURL, "sslmode=disable") {
			warnings = append(warnings, "DATABASE_URL has sslmode=disable — enable TLS if the database is reached over a network")
		}
	}
	return warnings, nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	if parsed, err := time.ParseDuration(value); err == nil {
		return parsed
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(seconds) * time.Second
	}
	return fallback
}

func boolEnv(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func intEnv(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
