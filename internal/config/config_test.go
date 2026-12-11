package config

import (
	"os"
	"strings"
	"testing"
)

const (
	validDatabaseURL = "postgresql://postgres.project:secret@aws-0-eu-central-1.pooler.supabase.com:6543/postgres?sslmode=require"
	otherDatabaseURL = "postgres://wearz:secret@db.example.com:5432/wearz?sslmode=disable"
)

func TestFromEnv(t *testing.T) {
	t.Run("uses default port", func(t *testing.T) {
		t.Setenv("DATABASE_URL", validDatabaseURL)
		t.Setenv("PORT", "")

		cfg, err := fromEnv()
		if err != nil {
			t.Fatalf("fromEnv() error = %v", err)
		}
		if cfg.HTTPAddr != ":8080" {
			t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
		}
		if cfg.DatabaseURL != validDatabaseURL {
			t.Errorf("DatabaseURL was not preserved")
		}
	})

	t.Run("uses configured port", func(t *testing.T) {
		t.Setenv("DATABASE_URL", validDatabaseURL)
		t.Setenv("PORT", "9090")

		cfg, err := fromEnv()
		if err != nil {
			t.Fatalf("fromEnv() error = %v", err)
		}
		if cfg.HTTPAddr != ":9090" {
			t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":9090")
		}
	})

	t.Run("requires database url", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		t.Setenv("PORT", "")

		_, err := fromEnv()
		if err == nil {
			t.Fatal("fromEnv() error = nil, want an error")
		}
		if !strings.Contains(err.Error(), "DATABASE_URL is required") {
			t.Errorf("error = %q, want it to mention DATABASE_URL", err)
		}
	})

	t.Run("rejects invalid ports", func(t *testing.T) {
		for _, port := range []string{"0", "-1", "65536", "not-a-port"} {
			t.Run(port, func(t *testing.T) {
				t.Setenv("DATABASE_URL", validDatabaseURL)
				t.Setenv("PORT", port)

				_, err := fromEnv()
				if err == nil {
					t.Fatal("fromEnv() error = nil, want an error")
				}
				if !strings.Contains(err.Error(), "PORT") {
					t.Errorf("error = %q, want it to mention PORT", err)
				}
			})
		}
	})
}

func TestFromEnvRejectsInvalidDatabaseURLs(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "wrong scheme", url: "mysql://user:secret@localhost:3306/wearz"},
		{name: "missing host", url: "postgres:///wearz"},
		{name: "missing username", url: "postgres://localhost:5432/wearz"},
		{name: "missing database name", url: "postgres://user:secret@localhost:5432"},
		{name: "malformed", url: "postgres://user:secret@[::1/db"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tt.url)
			t.Setenv("PORT", "")

			_, err := fromEnv()
			if err == nil {
				t.Fatal("fromEnv() error = nil, want an error")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("error leaks a credential: %q", err)
			}
		})
	}
}

func TestLoadReadsDotEnv(t *testing.T) {
	unsetEnv(t, "DATABASE_URL")
	unsetEnv(t, "PORT")
	t.Chdir(t.TempDir())

	content := "DATABASE_URL=" + validDatabaseURL + "\nPORT=9090\n"
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != validDatabaseURL {
		t.Errorf("DatabaseURL was not loaded from .env")
	}
	if cfg.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":9090")
	}
}

func TestLoadEnvironmentOverridesDotEnv(t *testing.T) {
	unsetEnv(t, "DATABASE_URL")
	unsetEnv(t, "PORT")
	t.Chdir(t.TempDir())

	content := "DATABASE_URL=" + validDatabaseURL + "\nPORT=9090\n"
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	t.Setenv("DATABASE_URL", otherDatabaseURL)
	t.Setenv("PORT", "7070")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != otherDatabaseURL {
		t.Errorf("DatabaseURL = environment value was not preferred")
	}
	if cfg.HTTPAddr != ":7070" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":7070")
	}
}

func TestLoadMalformedDotEnvDoesNotLeakValues(t *testing.T) {
	unsetEnv(t, "DATABASE_URL")
	unsetEnv(t, "PORT")
	t.Chdir(t.TempDir())

	content := "DATABASE_URL postgresql://user:supersecret@host:6543/postgres\n"
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Errorf("error leaks a credential: %q", err)
	}
}

func TestLoadWithoutDotEnv(t *testing.T) {
	unsetEnv(t, "DATABASE_URL")
	unsetEnv(t, "PORT")
	t.Chdir(t.TempDir())

	t.Setenv("DATABASE_URL", validDatabaseURL)
	t.Setenv("PORT", "8081")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v, want .env to be optional", err)
	}
	if cfg.HTTPAddr != ":8081" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8081")
	}
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()

	value, existed := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, value)
			return
		}
		_ = os.Unsetenv(key)
	})
}
