-- Session generation for JWT access validation (doc §10.3, §11.9.8).
-- Increment on login / refresh / kick invalidates previously issued access tokens
-- until their exp, when paired with a matching claim in JWT.

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS token_version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE users
  ADD CONSTRAINT chk_users_token_version_positive CHECK (token_version >= 1);

COMMENT ON COLUMN users.token_version IS 'Monotonic session generation; JWT must carry same value. New users start at 1 (see register/verify insert).';
