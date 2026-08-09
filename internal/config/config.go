// Package config loads process configuration from environment variables,
// 12-factor style. Everything the server needs is validated once at startup.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

// App environments accepted in APP_ENV.
const (
	EnvDev  = "dev"
	EnvTest = "test"
	EnvProd = "prod"
)

const defaultPort = "8080"

// Config is the process configuration.
type Config struct {
	// AppEnv is one of dev, test, or prod. Defaults to dev. test gates the
	// TestService registration and x-test-now handling.
	AppEnv string
	// DatabaseURL is the Postgres DSN. Required.
	DatabaseURL string
	// AuthToken is the single bearer token gating the API (spec §8.3).
	// Required.
	AuthToken string
	// Port is the TCP port the server listens on. Defaults to 8080.
	Port string
}

// Load reads and validates configuration from the environment.
func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:      os.Getenv("APP_ENV"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		AuthToken:   os.Getenv("AUTH_TOKEN"),
		Port:        os.Getenv("PORT"),
	}

	if cfg.AppEnv == "" {
		cfg.AppEnv = EnvDev
	}
	switch cfg.AppEnv {
	case EnvDev, EnvTest, EnvProd:
	default:
		return nil, fmt.Errorf("APP_ENV must be dev, test, or prod, got %q", cfg.AppEnv)
	}

	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if cfg.AuthToken == "" {
		return nil, errors.New("AUTH_TOKEN is required")
	}

	if cfg.Port == "" {
		cfg.Port = defaultPort
	}
	// Range-checked so PORT=0 cannot silently bind a random ephemeral port
	// and out-of-range values fail here, config-shaped, not at listen time.
	if n, err := strconv.Atoi(cfg.Port); err != nil || n < 1 || n > 65535 {
		return nil, fmt.Errorf("PORT must be a number in 1-65535, got %q", cfg.Port)
	}

	return cfg, nil
}
