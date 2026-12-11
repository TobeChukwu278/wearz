package database

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const testDatabaseURL = "postgresql://postgres.project:secret@aws-0-eu-central-1.pooler.supabase.com:6543/postgres?sslmode=require"

func TestPoolConfig(t *testing.T) {
	cfg, err := poolConfig(testDatabaseURL)
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}

	if cfg.MaxConns != 1 {
		t.Errorf("MaxConns = %d, want 1", cfg.MaxConns)
	}
	if cfg.MinConns != 0 {
		t.Errorf("MinConns = %d, want 0", cfg.MinConns)
	}
	assertTLSRequired(t, cfg.ConnConfig)
	if cfg.MaxConnLifetime != 30*time.Minute {
		t.Errorf("MaxConnLifetime = %v, want 30m", cfg.MaxConnLifetime)
	}
	if cfg.MaxConnLifetimeJitter != 5*time.Minute {
		t.Errorf("MaxConnLifetimeJitter = %v, want 5m", cfg.MaxConnLifetimeJitter)
	}
	if cfg.MaxConnIdleTime != 5*time.Minute {
		t.Errorf("MaxConnIdleTime = %v, want 5m", cfg.MaxConnIdleTime)
	}
	if cfg.HealthCheckPeriod != 30*time.Second {
		t.Errorf("HealthCheckPeriod = %v, want 30s", cfg.HealthCheckPeriod)
	}
	if cfg.ConnConfig.ConnectTimeout != 5*time.Second {
		t.Errorf("ConnectTimeout = %v, want 5s", cfg.ConnConfig.ConnectTimeout)
	}
	if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Errorf("DefaultQueryExecMode = %v, want simple protocol", cfg.ConnConfig.DefaultQueryExecMode)
	}
	if got := cfg.ConnConfig.RuntimeParams["application_name"]; got != "wearz" {
		t.Errorf("application_name = %q, want %q", got, "wearz")
	}
}

func TestPoolConfigRequiresTLS(t *testing.T) {
	const baseURL = "postgresql://postgres.project:supersecret@aws-0-eu-central-1.pooler.supabase.com:6543/postgres"

	tests := []struct {
		name string
		url  string
	}{
		{name: "sslmode disable", url: baseURL + "?sslmode=disable"},
		{name: "sslmode allow", url: baseURL + "?sslmode=allow"},
		{name: "sslmode prefer", url: baseURL + "?sslmode=prefer"},
		{name: "sslmode empty", url: baseURL + "?sslmode="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := poolConfig(tt.url)
			if !errors.Is(err, errSSLRequired) {
				t.Fatalf("poolConfig() error = %v, want errSSLRequired", err)
			}
			if strings.Contains(err.Error(), "supersecret") || strings.Contains(err.Error(), "postgresql://") {
				t.Errorf("error leaks the connection string: %q", err)
			}
		})
	}
}

func TestPoolConfigAcceptsSecureTLSModes(t *testing.T) {
	const baseURL = "postgresql://postgres.project:supersecret@aws-0-eu-central-1.pooler.supabase.com:6543/postgres"

	for _, mode := range []string{"require", "verify-ca", "verify-full"} {
		t.Run(mode, func(t *testing.T) {
			cfg, err := poolConfig(baseURL + "?sslmode=" + mode)
			if err != nil {
				t.Fatalf("poolConfig() error = %v", err)
			}
			assertTLSRequired(t, cfg.ConnConfig)
		})
	}
}

func TestPoolConfigDefaultsMissingSSLModeToRequire(t *testing.T) {
	const baseURL = "postgresql://postgres.project:supersecret@aws-0-eu-central-1.pooler.supabase.com:6543/postgres"

	cfg, err := poolConfig(baseURL)
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}
	assertTLSRequired(t, cfg.ConnConfig)
}

func TestPoolConfigRejectsInvalidURLWithoutLeakingIt(t *testing.T) {
	invalidURL := "postgresql://user:supersecret@[::1/db"

	_, err := poolConfig(invalidURL)
	if err == nil {
		t.Fatal("poolConfig() error = nil, want an error")
	}
	if strings.Contains(err.Error(), "supersecret") || strings.Contains(err.Error(), "postgresql://") {
		t.Errorf("error leaks the connection string: %q", err)
	}
}

func TestNewIsLazy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	db, err := New(ctx, "postgresql://wearz:secret@127.0.0.1:1/wearz?sslmode=require")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer db.Close()

	if db.Pool() == nil {
		t.Fatal("Pool() = nil")
	}
	if db.healthCheckTimeout != 10*time.Second {
		t.Errorf("healthCheckTimeout = %v, want 10s", db.healthCheckTimeout)
	}
}

func TestPingAppliesTimeout(t *testing.T) {
	const timeout = 50 * time.Millisecond
	db := &DB{healthCheckTimeout: timeout}

	done := make(chan error, 1)
	go func() {
		done <- db.pingWith(context.Background(), pingerFunc(func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}))
	}()

	select {
	case err := <-done:
		if got, want := err.Error(), "database: readiness check failed (timeout)"; got != want {
			t.Errorf("Ping() error = %q, want %q", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("Ping() did not respect the readiness timeout")
	}
}

func TestPingRespectsParentCancellation(t *testing.T) {
	db := &DB{healthCheckTimeout: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- db.pingWith(ctx, pingerFunc(func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}))
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		if got, want := err.Error(), "database: readiness check failed (canceled)"; got != want {
			t.Errorf("Ping() error = %q, want %q", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("Ping() did not respect parent context cancellation")
	}
}

func TestPingSanitizesErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		category string
	}{
		{name: "canceled", err: fmt.Errorf("wrapped: %w", context.Canceled), category: pingFailureCanceled},
		{name: "deadline", err: context.DeadlineExceeded, category: pingFailureTimeout},
		{name: "authentication", err: &pgconn.PgError{Code: "28P01", Message: `password authentication failed for user "postgres.project"`}, category: pingFailureAuthentication},
		{name: "database missing", err: &pgconn.PgError{Code: "3D000", Message: `database "secretdb" does not exist`}, category: pingFailureDatabase},
		{name: "unavailable", err: &pgconn.PgError{Code: "57P03", Message: "the database system is starting up"}, category: pingFailureUnavailable},
		{name: "server error", err: &pgconn.PgError{Code: "42P01", Message: `relation "private_table" does not exist`}, category: pingFailureServer},
		{name: "connect", err: &pgconn.ConnectError{}, category: pingFailureConnection},
		{name: "network", err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}, category: pingFailureNetwork},
		{name: "network timeout", err: &net.DNSError{Err: "timed out", IsTimeout: true}, category: pingFailureTimeout},
		{name: "unknown", err: errors.New("dial postgresql://user:supersecret@db.example.com:6543/postgres: boom"), category: pingFailureUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &DB{healthCheckTimeout: time.Second}

			err := db.pingWith(context.Background(), pingerFunc(func(context.Context) error {
				return tt.err
			}))
			if err == nil {
				t.Fatal("Ping() error = nil, want an error")
			}

			want := "database: readiness check failed (" + tt.category + ")"
			if got := err.Error(); got != want {
				t.Errorf("Ping() error = %q, want %q", got, want)
			}

			for _, secret := range []string{
				"supersecret",
				"postgresql://",
				"db.example.com",
				"postgres.project",
				"secretdb",
				"private_table",
			} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("Ping() error leaks %q: %q", secret, err)
				}
			}
		})
	}
}

type pingerFunc func(context.Context) error

func (f pingerFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func assertTLSRequired(t *testing.T, config *pgx.ConnConfig) {
	t.Helper()

	if config.TLSConfig == nil {
		t.Fatal("TLSConfig = nil, want TLS required")
	}
	for i, fallback := range config.Fallbacks {
		if fallback.TLSConfig == nil {
			t.Errorf("Fallbacks[%d] permits an unencrypted connection", i)
		}
	}
}
