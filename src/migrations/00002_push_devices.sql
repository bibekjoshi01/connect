-- +goose Up
CREATE TABLE connect.push_devices (
 session_digest bytea PRIMARY KEY REFERENCES connect.sessions(digest) ON DELETE CASCADE,
 fcm_token text NOT NULL CHECK (octet_length(fcm_token) BETWEEN 20 AND 4096),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM connect.push_devices) THEN
  RAISE EXCEPTION 'refusing to discard push registrations';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE connect.push_devices;
