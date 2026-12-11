// Package database manages the PostgreSQL connection pool.
package database

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Vercel runs many independent, short-lived instances, and each instance
	// owns its own pool. Start with a single connection per instance so a
	// fleet of instances does not exhaust the transaction pooler.
	defaultMaxConns = 1
	defaultMinConns = 0

	defaultMaxConnLifetime       = 30 * time.Minute
	defaultMaxConnLifetimeJitter = 5 * time.Minute
	defaultMaxConnIdleTime       = 5 * time.Minute
	defaultHealthCheckPeriod     = 30 * time.Second
	defaultConnectTimeout        = 5 * time.Second
	defaultHealthCheckTimeout    = 10 * time.Second
)

var errSSLRequired = errors.New("database: SSL is required; use sslmode=require, verify-ca, or verify-full in DATABASE_URL")

// Readiness failure categories are safe to log. They describe the kind of
// failure without including hostnames, database names, usernames, connection
// strings, passwords, or raw driver errors.
const (
	pingFailureCanceled       = "canceled"
	pingFailureTimeout        = "timeout"
	pingFailureAuthentication = "authentication"
	pingFailureDatabase       = "database_not_found"
	pingFailureUnavailable    = "unavailable"
	pingFailureServer         = "server_error"
	pingFailureNetwork        = "network"
	pingFailureConnection     = "connection"
	pingFailureUnknown        = "unknown"
)

type pingFailure struct {
	category string
}

func (e *pingFailure) Error() string {
	return "database: readiness check failed (" + e.category + ")"
}

// DB owns the application's PostgreSQL connection pool.
type DB struct {
	pool               *pgxpool.Pool
	healthCheckTimeout time.Duration
}

// New creates a connection pool. It does not open connections eagerly; the
// first query or health check establishes them. Use Ping to verify
// connectivity.
func New(ctx context.Context, databaseURL string) (*DB, error) {
	poolConfig, err := poolConfig(databaseURL)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("database: create pool: %w", err)
	}

	return &DB{
		pool:               pool,
		healthCheckTimeout: defaultHealthCheckTimeout,
	}, nil
}

func poolConfig(databaseURL string) (*pgxpool.Config, error) {
	databaseURL, err := requireSSLMode(databaseURL)
	if err != nil {
		return nil, err
	}

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// pgx parse errors can include the connection string, so do not wrap.
		return nil, errors.New("database: invalid connection string")
	}

	// pgx treats a missing sslmode as "prefer", which can fall back to an
	// unencrypted connection. Require TLS on the primary connection and on
	// every fallback so an insecure URL fails at startup instead.
	if config.ConnConfig.TLSConfig == nil {
		return nil, errSSLRequired
	}
	for _, fallback := range config.ConnConfig.Fallbacks {
		if fallback.TLSConfig == nil {
			return nil, errSSLRequired
		}
	}

	config.MaxConns = defaultMaxConns
	config.MinConns = defaultMinConns
	config.MaxConnLifetime = defaultMaxConnLifetime
	config.MaxConnLifetimeJitter = defaultMaxConnLifetimeJitter
	config.MaxConnIdleTime = defaultMaxConnIdleTime
	config.HealthCheckPeriod = defaultHealthCheckPeriod
	config.ConnConfig.ConnectTimeout = defaultConnectTimeout

	// Supabase's transaction pooler does not support prepared statements.
	// Simple protocol keeps every query compatible with pooled connections.
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	config.ConnConfig.RuntimeParams["application_name"] = "wearz"

	return config, nil
}

// requireSSLMode defaults a missing sslmode to require. Supabase URLs often
// omit it, and pgx's default of "prefer" can silently connect unencrypted.
// Explicit modes are left alone; the TLS check in poolConfig rejects any
// insecure value that pgx turns into an unencrypted connection or fallback.
// Non-URL connection strings are passed through unchanged.
func requireSSLMode(databaseURL string) (string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		// url.Parse errors include the raw value, so do not surface them.
		return "", errors.New("database: invalid connection string")
	}

	switch strings.ToLower(parsed.Scheme) {
	case "postgres", "postgresql":
	default:
		return databaseURL, nil
	}

	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return "", errors.New("database: invalid connection string")
	}
	if query.Has("sslmode") {
		return databaseURL, nil
	}

	if parsed.RawQuery == "" {
		parsed.RawQuery = "sslmode=require"
	} else {
		parsed.RawQuery += "&sslmode=require"
	}
	return parsed.String(), nil
}

// pinger is the readiness check's internal seam. The pool satisfies it in
// production; tests provide fakes to exercise timeout and error handling.
type pinger interface {
	Ping(ctx context.Context) error
}

// Ping verifies that the database is reachable. The check is bounded by the
// readiness timeout, and the caller's context still cancels it immediately.
// Errors returned here are safe to log: they contain a fixed message and a
// broad category, never the underlying driver error.
func (db *DB) Ping(ctx context.Context) error {
	return db.pingWith(ctx, db.pool)
}

func (db *DB) pingWith(ctx context.Context, p pinger) error {
	ctx, cancel := context.WithTimeout(ctx, db.healthCheckTimeout)
	defer cancel()

	if err := p.Ping(ctx); err != nil {
		return &pingFailure{category: classifyPingError(err)}
	}
	return nil
}

func classifyPingError(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return pingFailureCanceled
	case errors.Is(err, context.DeadlineExceeded):
		return pingFailureTimeout
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case strings.HasPrefix(pgErr.Code, "28"):
			return pingFailureAuthentication
		case pgErr.Code == "3D000":
			return pingFailureDatabase
		case strings.HasPrefix(pgErr.Code, "08"),
			strings.HasPrefix(pgErr.Code, "53"),
			strings.HasPrefix(pgErr.Code, "57"):
			return pingFailureUnavailable
		default:
			return pingFailureServer
		}
	}

	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return pingFailureConnection
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return pingFailureTimeout
		}
		return pingFailureNetwork
	}

	return pingFailureUnknown
}

// Pool returns the underlying pool for query execution. Callers must not close
// it; use Close instead.
func (db *DB) Pool() *pgxpool.Pool {
	return db.pool
}

// Close closes the pool and waits for its connections to shut down.
func (db *DB) Close() {
	db.pool.Close()
}
