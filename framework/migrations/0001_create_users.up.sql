-- Minimal user table for email+password auth.
-- Note: keep email normalized (e.g. lowercase) at the application layer.
-- uuid: UUID v7, generated in Go (github.com/gofrs/uuid) on insert — no DB default.

CREATE OR REPLACE FUNCTION trigger_set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE IF NOT EXISTS users (
  id            BIGSERIAL PRIMARY KEY,
  uuid          UUID NOT NULL,
  email         TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  status        SMALLINT NOT NULL DEFAULT 1,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_login_at TIMESTAMPTZ
);

COMMENT ON COLUMN users.status IS 'SMALLINT enum in app code: 1 = active, 2 = banned; add values only with a migration + shared constants.';

CREATE UNIQUE INDEX IF NOT EXISTS ux_users_uuid ON users (uuid);
CREATE UNIQUE INDEX IF NOT EXISTS ux_users_email ON users (email);

DROP TRIGGER IF EXISTS tr_users_set_updated_at ON users;
CREATE TRIGGER tr_users_set_updated_at
BEFORE UPDATE ON users
FOR EACH ROW
EXECUTE FUNCTION trigger_set_updated_at();

