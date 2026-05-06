ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_token_version_positive;
ALTER TABLE users DROP COLUMN IF EXISTS token_version;
