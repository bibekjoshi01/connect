// Package postgres implements account-owned storage interfaces with PostgreSQL.
package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"connect.local/api/internal/accounts"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct{ db *sql.DB }

func New(db *sql.DB) *Repository { return &Repository{db: db} }

var _ accounts.Repository = (*Repository)(nil)

func unique(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return pg.ConstraintName
	}
	return ""
}
func unavailable(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return accounts.ErrUnauthorized
	}
	return accounts.ErrUnavailable
}
func (r *Repository) transaction(ctx context.Context, fn func(context.Context, *sql.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return accounts.ErrUnavailable
	}
	defer tx.Rollback()
	if err = fn(ctx, tx); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return accounts.ErrUnavailable
	}
	return nil
}
func insertCodes(ctx context.Context, tx *sql.Tx, id string, codes [][]byte) error {
	for _, digest := range codes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO connect.recovery_codes(digest,account_id) VALUES($1,$2)`, digest, id); err != nil {
			return accounts.ErrUnavailable
		}
	}
	return nil
}
func insertSession(ctx context.Context, tx *sql.Tx, profile accounts.Profile, token, deviceID string) (accounts.Session, error) {
	digest, err := accounts.Digest(token)
	if err != nil {
		return accounts.Session{}, accounts.ErrUnavailable
	}
	result := accounts.Session{Token: token, Profile: profile}
	// One DB timestamp defines both issuance and the absolute seven-day deadline.
	err = tx.QueryRowContext(ctx, `WITH stamp AS (SELECT clock_timestamp() AS now)
 INSERT INTO connect.sessions(digest,account_id,device_id,issued_at,expires_at)
 SELECT $1,$2,$3,now,now+interval '168 hours' FROM stamp RETURNING expires_at`, digest, profile.AccountID, deviceID).Scan(&result.ExpiresAt)
	if err != nil {
		return accounts.Session{}, accounts.ErrUnavailable
	}
	return result, nil
}
func revoke(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE connect.sessions SET revoked_at=clock_timestamp() WHERE account_id=$1 AND revoked_at IS NULL`, id)
	if err != nil {
		return accounts.ErrUnavailable
	}
	return nil
}
func replaceCodes(ctx context.Context, tx *sql.Tx, id string, codes [][]byte) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM connect.recovery_codes WHERE account_id=$1`, id); err != nil {
		return accounts.ErrUnavailable
	}
	return insertCodes(ctx, tx, id, codes)
}
func (r *Repository) Register(ctx context.Context, e accounts.Enrollment) (accounts.Session, error) {
	var result accounts.Session
	err := r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO connect.accounts(id,username,cidn,password_salt,password_hash) VALUES($1,$2,$3,$4,$5)`, e.Profile.AccountID, e.Profile.Username, e.Profile.CIDN, e.Password.Salt, e.Password.Hash)
		if err != nil {
			switch unique(err) {
			case "accounts_username_key":
				return accounts.ErrConflict
			case "accounts_pkey", "accounts_cidn_key":
				return accounts.ErrIdentifierCollision
			default:
				return accounts.ErrUnavailable
			}
		}
		if err = insertCodes(ctx, tx, e.Profile.AccountID, e.Codes); err != nil {
			return err
		}
		result, err = insertSession(ctx, tx, e.Profile, e.Token, e.DeviceID)
		return err
	})
	if err != nil {
		return accounts.Session{}, err
	}
	return result, nil
}

const credentialColumns = `a.id,a.username,a.cidn,a.password_salt,a.password_hash,a.credential_version`

type scanner interface{ Scan(...any) error }

func scanCredential(row scanner) (accounts.Credential, error) {
	var c accounts.Credential
	err := row.Scan(&c.Profile.AccountID, &c.Profile.Username, &c.Profile.CIDN, &c.Password.Salt, &c.Password.Hash, &c.Version)
	if err != nil {
		return accounts.Credential{}, unavailable(err)
	}
	return c, nil
}
func (r *Repository) Credentials(ctx context.Context, cidn string) (accounts.Credential, error) {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	return scanCredential(r.db.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM connect.accounts a WHERE a.cidn=$1`, cidn))
}
func lockAccount(ctx context.Context, tx *sql.Tx, id string) (accounts.Credential, error) {
	return scanCredential(tx.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM connect.accounts a WHERE a.id=$1 FOR UPDATE`, id))
}
func sameCredential(a, b accounts.Credential) bool {
	return a.Profile.AccountID == b.Profile.AccountID && a.Version == b.Version && bytes.Equal(a.Password.Salt, b.Password.Salt) && bytes.Equal(a.Password.Hash, b.Password.Hash)
}
func (r *Repository) Login(ctx context.Context, expected accounts.Credential, token, deviceID string) (accounts.Session, error) {
	var result accounts.Session
	err := r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, err := lockAccount(ctx, tx, expected.Profile.AccountID)
		if err != nil {
			return err
		}
		if !sameCredential(current, expected) {
			return accounts.ErrUnauthorized
		}
		if err = revoke(ctx, tx, current.Profile.AccountID); err != nil {
			return err
		}
		result, err = insertSession(ctx, tx, current.Profile, token, deviceID)
		return err
	})
	if err != nil {
		return accounts.Session{}, err
	}
	return result, nil
}

const liveSession = `s.digest=$1 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()`

func scanProfile(row scanner) (accounts.Profile, error) {
	var p accounts.Profile
	if err := row.Scan(&p.AccountID, &p.Username, &p.CIDN); err != nil {
		return p, unavailable(err)
	}
	return p, nil
}
func (r *Repository) Profile(ctx context.Context, digest []byte) (accounts.Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	return scanProfile(r.db.QueryRowContext(ctx, `SELECT a.id,a.username,a.cidn FROM connect.sessions s JOIN connect.accounts a ON a.id=s.account_id WHERE `+liveSession, digest))
}

// Resolve account without locking a session, then lock account FIRST. Login,
// logout, recovery and all authenticated mutations share this lock order.
func lockSessionAccount(ctx context.Context, tx *sql.Tx, digest []byte) (accounts.Credential, error) {
	var id string
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM connect.sessions WHERE digest=$1`, digest).Scan(&id); err != nil {
		return accounts.Credential{}, unavailable(err)
	}
	c, err := lockAccount(ctx, tx, id)
	if err != nil {
		return c, err
	}
	var valid bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM connect.sessions s WHERE `+liveSession+`)`, digest).Scan(&valid); err != nil {
		return c, accounts.ErrUnavailable
	}
	if !valid {
		return c, accounts.ErrUnauthorized
	}
	return c, nil
}
func (r *Repository) Rename(ctx context.Context, digest []byte, username string) (accounts.Profile, error) {
	var result accounts.Profile
	err := r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		c, err := lockSessionAccount(ctx, tx, digest)
		if err != nil {
			return err
		}
		result = c.Profile
		result.Username = username
		_, err = tx.ExecContext(ctx, `UPDATE connect.accounts SET username=$2 WHERE id=$1`, result.AccountID, username)
		if unique(err) == "accounts_username_key" {
			return accounts.ErrConflict
		}
		if err != nil {
			return accounts.ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return accounts.Profile{}, err
	}
	return result, nil
}
func (r *Repository) Logout(ctx context.Context, digest []byte) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := lockSessionAccount(ctx, tx, digest)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE connect.sessions SET revoked_at=clock_timestamp() WHERE digest=$1`, digest); err != nil {
			return accounts.ErrUnavailable
		}
		return nil
	})
}
func updatePassword(ctx context.Context, tx *sql.Tx, id string, secret accounts.PasswordHash) error {
	_, err := tx.ExecContext(ctx, `UPDATE connect.accounts SET password_salt=$2,password_hash=$3,credential_version=credential_version+1 WHERE id=$1`, id, secret.Salt, secret.Hash)
	if err != nil {
		return accounts.ErrUnavailable
	}
	return nil
}
func (r *Repository) ChangePassword(ctx context.Context, digest []byte, expected accounts.Credential, secret accounts.PasswordHash) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, err := lockSessionAccount(ctx, tx, digest)
		if err != nil {
			return err
		}
		if !sameCredential(current, expected) {
			return accounts.ErrUnauthorized
		}
		if err = updatePassword(ctx, tx, current.Profile.AccountID, secret); err != nil {
			return err
		}
		return revoke(ctx, tx, current.Profile.AccountID)
	})
}
func (r *Repository) ReplaceCodes(ctx context.Context, digest []byte, expected accounts.Credential, codes [][]byte) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, err := lockSessionAccount(ctx, tx, digest)
		if err != nil {
			return err
		}
		if !sameCredential(current, expected) {
			return accounts.ErrUnauthorized
		}
		return replaceCodes(ctx, tx, current.Profile.AccountID, codes)
	})
}
func (r *Repository) RecoveryProfile(ctx context.Context, digest []byte) (accounts.Profile, error) {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	return scanProfile(r.db.QueryRowContext(ctx, `SELECT a.id,a.username,a.cidn FROM connect.recovery_codes c JOIN connect.accounts a ON a.id=c.account_id WHERE c.digest=$1`, digest))
}
func (r *Repository) Recover(ctx context.Context, digest []byte, expected accounts.Profile, secret accounts.PasswordHash, codes [][]byte) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, err := lockAccount(ctx, tx, expected.AccountID)
		if err != nil {
			return err
		}
		var valid bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM connect.recovery_codes WHERE digest=$1 AND account_id=$2)`, digest, current.Profile.AccountID).Scan(&valid); err != nil {
			return accounts.ErrUnavailable
		}
		if !valid {
			return accounts.ErrUnauthorized
		}
		if err = updatePassword(ctx, tx, current.Profile.AccountID, secret); err != nil {
			return err
		}
		if err = replaceCodes(ctx, tx, current.Profile.AccountID, codes); err != nil {
			return err
		}
		return revoke(ctx, tx, current.Profile.AccountID)
	})
}
func (r *Repository) Admit(ctx context.Context, digest []byte, limit int) error {
	if limit < 1 || limit > 10 || len(digest) != 32 {
		return accounts.ErrInvalid
	}
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		// Bounded, shared admission for known AND unknown identifiers. No per-process
		// bypass and no unbounded attacker-controlled bucket table.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(6302212004)`); err != nil {
			return accounts.ErrUnavailable
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM connect.auth_limits WHERE digest IN (SELECT digest FROM connect.auth_limits WHERE expires_at<=clock_timestamp() LIMIT 1000)`); err != nil {
			return accounts.ErrUnavailable
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM connect.auth_limits`).Scan(&count); err != nil {
			return accounts.ErrUnavailable
		}
		var attempts int
		var expired bool
		err := tx.QueryRowContext(ctx, `SELECT attempts,expires_at<=clock_timestamp() FROM connect.auth_limits WHERE digest=$1`, digest).Scan(&attempts, &expired)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return accounts.ErrUnavailable
		}
		if attempts >= limit && !expired {
			return accounts.ErrLimited
		}
		if errors.Is(err, sql.ErrNoRows) {
			if count >= 10000 {
				return accounts.ErrLimited
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO connect.auth_limits(digest,attempts,expires_at) VALUES($1,1,clock_timestamp()+interval '1 minute')`, digest)
		} else if expired {
			// Cleanup is bounded, so this particular expired row may survive a
			// sweep. Reset it here rather than extending the effective lockout.
			_, err = tx.ExecContext(ctx, `UPDATE connect.auth_limits SET attempts=1,expires_at=clock_timestamp()+interval '1 minute' WHERE digest=$1`, digest)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE connect.auth_limits SET attempts=attempts+1 WHERE digest=$1`, digest)
		}
		if err != nil {
			return accounts.ErrUnavailable
		}
		return nil
	})
}
func (r *Repository) Cleanup(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, accounts.OperationTimeout)
	defer cancel()
	for _, query := range []string{
		`DELETE FROM connect.sessions WHERE digest IN (SELECT digest FROM connect.sessions WHERE expires_at<=clock_timestamp() OR revoked_at IS NOT NULL LIMIT 1000 FOR UPDATE SKIP LOCKED)`,
		`DELETE FROM connect.auth_limits WHERE digest IN (SELECT digest FROM connect.auth_limits WHERE expires_at<=clock_timestamp() LIMIT 1000 FOR UPDATE SKIP LOCKED)`,
	} {
		if _, err := r.db.ExecContext(ctx, query); err != nil {
			return accounts.ErrUnavailable
		}
	}
	return nil
}
