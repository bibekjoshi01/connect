// Package database owns PostgreSQL infrastructure; it contains no account logic.
package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"connect.local/api/src/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	connMaxLifetime = 30 * time.Minute
	connMaxIdleTime = 5 * time.Minute

	// retryInterval is the pause between startup connectivity attempts.
	retryInterval = 250 * time.Millisecond
)

// Errors are intentionally generic: driver details can contain connection
// strings or hostnames and must not reach logs or HTTP clients.
var (
	errInvalidConfig = errors.New("invalid PostgreSQL connection configuration")
	errUnavailable   = errors.New("PostgreSQL unavailable before startup deadline")
	errReadiness     = errors.New("PostgreSQL readiness unavailable")
	errSchemaStale   = errors.New("PostgreSQL schema is not current")
)

// readinessQuery returns the highest applied migration version and whether the
// baseline auth tables exist. $1 is the expected migration version: the
// push_devices table is only required once that version is 2 or higher.
const readinessQuery = `SELECT COALESCE(MAX(version_id), 0),
  to_regnamespace('connect') IS NOT NULL
  AND to_regclass('connect.accounts') IS NOT NULL
  AND to_regclass('connect.sessions') IS NOT NULL
  AND to_regclass('connect.recovery_codes') IS NOT NULL
  AND to_regclass('connect.auth_limits') IS NOT NULL
  AND ($1 < 2 OR to_regclass('connect.push_devices') IS NOT NULL)
 FROM public.goose_db_version WHERE is_applied`

// Open creates a pooled PostgreSQL handle from the configuration.
// It does not connect; use WaitAvailable to verify connectivity.
func Open(cfg config.Config) (*sql.DB, error) {
	connection, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errInvalidConfig
	}
	connection.ConnectTimeout = cfg.DBConnectTimeout
	db := stdlib.OpenDB(*connection)
	db.SetMaxOpenConns(cfg.DBMaxOpen)
	db.SetMaxIdleConns(cfg.DBMaxIdle)
	db.SetConnMaxLifetime(connMaxLifetime)
	db.SetConnMaxIdleTime(connMaxIdleTime)
	return db, nil
}

// WaitAvailable retries startup connectivity within the caller's total deadline.
// Connection/driver errors are deliberately not returned to logs or HTTP clients.
func WaitAvailable(ctx context.Context, db *sql.DB, attemptTimeout time.Duration) error {
	for {
		attempt, cancel := context.WithTimeout(ctx, attemptTimeout)
		err := db.PingContext(attempt)
		cancel()
		if err == nil {
			return nil
		}
		timer := time.NewTimer(retryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errUnavailable
		case <-timer.C:
		}
	}
}

// Ready is read-only. Check the baseline tables as well as the version: the old
// schema-only migration also used version 1 and must never report auth readiness.
func Ready(ctx context.Context, db *sql.DB, expectedVersion int64) error {
	var version int64
	var authSchemaExists bool
	if err := db.QueryRowContext(ctx, readinessQuery, expectedVersion).Scan(&version, &authSchemaExists); err != nil {
		return errReadiness
	}
	if version != expectedVersion || !authSchemaExists {
		return errSchemaStale
	}
	return nil
}