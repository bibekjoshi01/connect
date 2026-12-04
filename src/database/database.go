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

func Open(cfg config.Config) (*sql.DB, error) {
	connection, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	connection.ConnectTimeout = cfg.DBConnectTimeout
	db := stdlib.OpenDB(*connection)
	db.SetMaxOpenConns(cfg.DBMaxOpen)
	db.SetMaxIdleConns(cfg.DBMaxIdle)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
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
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.New("PostgreSQL unavailable before startup deadline")
		case <-timer.C:
		}
	}
}

// Ready is read-only. Check the baseline tables as well as the version: the old
// schema-only migration also used version 1 and must never report auth readiness.
func Ready(ctx context.Context, db *sql.DB, expectedVersion int64) error {
	var version int64
	var authSchemaExists bool
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0),
  to_regnamespace('connect') IS NOT NULL
  AND to_regclass('connect.accounts') IS NOT NULL
  AND to_regclass('connect.sessions') IS NOT NULL
  AND to_regclass('connect.recovery_codes') IS NOT NULL
  AND to_regclass('connect.auth_limits') IS NOT NULL
  AND ($1 < 2 OR to_regclass('connect.push_devices') IS NOT NULL)
 FROM public.goose_db_version WHERE is_applied`, expectedVersion).Scan(&version, &authSchemaExists)
	if err != nil {
		return errors.New("PostgreSQL readiness unavailable")
	}
	if version != expectedVersion || !authSchemaExists {
		return errors.New("PostgreSQL schema is not current")
	}
	return nil
}
