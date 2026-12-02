-- +goose Up
-- Fresh-database baseline for the password/CIDN accounts API.
-- Existing databases with an earlier migration history need a separate transition.
CREATE SCHEMA connect;
COMMENT ON SCHEMA connect IS 'Connect application-owned authentication and account storage';

CREATE TABLE connect.accounts (
 id uuid PRIMARY KEY,
 username text COLLATE "C" NOT NULL UNIQUE CHECK (username ~ '^[a-z][a-z0-9_]{2,31}$'),
 cidn text COLLATE "C" NOT NULL UNIQUE CHECK (cidn ~ '^[0-9]{10}$' AND cidn <> repeat(left(cidn,1),10)),
 password_salt bytea NOT NULL CHECK (octet_length(password_salt)=16),
 password_hash bytea NOT NULL CHECK (octet_length(password_hash)=32),
 password_format integer NOT NULL DEFAULT 1 CHECK (password_format=1),
 credential_version bigint NOT NULL DEFAULT 1 CHECK (credential_version>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- +goose StatementBegin
CREATE FUNCTION connect.protect_account_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.id IS DISTINCT FROM OLD.id OR NEW.cidn IS DISTINCT FROM OLD.cidn THEN
  RAISE EXCEPTION 'Account identity is immutable';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_account_identity BEFORE UPDATE ON connect.accounts
 FOR EACH ROW EXECUTE FUNCTION connect.protect_account_identity();
CREATE TABLE connect.sessions (
 digest bytea PRIMARY KEY CHECK (octet_length(digest)=32),
 account_id uuid NOT NULL REFERENCES connect.accounts(id),
 device_id uuid NOT NULL,
 issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz,
 CHECK (expires_at>issued_at)
);
CREATE UNIQUE INDEX one_unrevoked_session_per_account ON connect.sessions(account_id) WHERE revoked_at IS NULL;
CREATE INDEX sessions_expiry ON connect.sessions(expires_at);
CREATE TABLE connect.recovery_codes (
 digest bytea PRIMARY KEY CHECK (octet_length(digest)=32),
 account_id uuid NOT NULL REFERENCES connect.accounts(id)
);
CREATE INDEX recovery_codes_account ON connect.recovery_codes(account_id);
CREATE TABLE connect.auth_limits (
 digest bytea PRIMARY KEY CHECK (octet_length(digest)=32),
 attempts integer NOT NULL CHECK (attempts BETWEEN 1 AND 10),
 expires_at timestamptz NOT NULL
);
CREATE INDEX auth_limits_expiry ON connect.auth_limits(expires_at);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM connect.accounts) OR EXISTS (SELECT 1 FROM connect.sessions)
 OR EXISTS (SELECT 1 FROM connect.recovery_codes) OR EXISTS (SELECT 1 FROM connect.auth_limits)
 THEN RAISE EXCEPTION 'Refusing to remove nonempty password identity or throttle tables';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE connect.auth_limits;
DROP TABLE connect.recovery_codes;
DROP TABLE connect.sessions;
DROP TABLE connect.accounts;
DROP FUNCTION connect.protect_account_identity();
-- RESTRICT protects any application objects not owned by this migration.
DROP SCHEMA connect RESTRICT;
