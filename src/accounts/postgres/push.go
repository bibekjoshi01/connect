package postgres

import (
	"connect.local/api/src/accounts"
	"context"
	"database/sql"
)

func (r *Repository) SetPushToken(ctx context.Context, digest []byte, address string) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := lockSessionAccount(ctx, tx, digest); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO connect.push_devices(session_digest,fcm_token) VALUES($1,$2)
   ON CONFLICT(session_digest) DO UPDATE SET fcm_token=EXCLUDED.fcm_token,updated_at=clock_timestamp()`, digest, address); err != nil {
			return accounts.ErrUnavailable
		}
		return nil
	})
}
func (r *Repository) DeletePushToken(ctx context.Context, digest []byte) error {
	return r.transaction(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := lockSessionAccount(ctx, tx, digest); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM connect.push_devices WHERE session_digest=$1`, digest); err != nil {
			return accounts.ErrUnavailable
		}
		return nil
	})
}
func (r *Repository) PushTarget(ctx context.Context, cidn string) (accounts.PushTarget, error) {
	var target accounts.PushTarget
	var digest []byte
	err := r.db.QueryRowContext(ctx, `SELECT a.id::text,a.username,a.cidn,s.digest,d.fcm_token FROM connect.accounts a
 JOIN connect.sessions s ON s.account_id=a.id JOIN connect.push_devices d ON d.session_digest=s.digest
 WHERE a.cidn=$1 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()`, cidn).Scan(&target.Profile.AccountID, &target.Profile.Username, &target.Profile.CIDN, &digest, &target.Address)
	if err != nil {
		return target, unavailable(err)
	}
	if len(digest) != 32 {
		return target, accounts.ErrUnavailable
	}
	copy(target.SessionTag[:], digest)
	return target, nil
}
