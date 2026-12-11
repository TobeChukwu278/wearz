// Package config loads and validates the configuration WEARZ needs to run.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const defaultPort = 8080

// Config is the runtime configuration for the HTTP server and database.
type Config struct {
	// HTTPAddr is the address the local HTTP server listens on.
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection URL. Never log this value.
	DatabaseURL string
}

// Load loads .env when it is present, then reads configuration from the
// environment. Existing environment variables take precedence over .env, and
// .env is never required. This makes the same loader usable in production,
// where configuration comes from the process environment.
func Load() (Config, error) {
	if err := loadDotEnv(); err != nil {
		return Config{}, err
	}
	return fromEnv()
}

func loadDotEnv() error {
	if err := godotenv.Load(); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		// godotenv parse errors can include the offending line, which may
		// contain credentials. Never surface the underlying error.
		return errors.New("config: could not load .env")
	}
	return nil
}

func fromEnv() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if err := validateDatabaseURL(databaseURL); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}

	port, err := readPort(os.Getenv("PORT"))
	if err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}

	return Config{
		HTTPAddr:    fmt.Sprintf(":%d", port),
		DatabaseURL: databaseURL,
	}, nil
}

func readPort(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultPort, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New("PORT must be a number between 1 and 65535")
	}
	return port, nil
}

func validateDatabaseURL(raw string) error {
	if raw == "" {
		return errors.New("DATABASE_URL is required")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		// url.Parse errors include the raw value, so do not surface them.
		return errors.New("DATABASE_URL must be a valid URL")
	}

	if !strings.EqualFold(parsed.Scheme, "postgres") && !strings.EqualFold(parsed.Scheme, "postgresql") {
		return errors.New("DATABASE_URL must use the postgres:// or postgresql:// scheme")
	}
	if parsed.Host == "" {
		return errors.New("DATABASE_URL must include a host")
	}
	if parsed.User == nil || parsed.User.Username() == "" {
		return errors.New("DATABASE_URL must include a username")
	}
	if strings.Trim(parsed.Path, "/") == "" {
		return errors.New("DATABASE_URL must include a database name")
	}

	return nil
}
