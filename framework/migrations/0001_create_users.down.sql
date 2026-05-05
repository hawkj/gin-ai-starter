DROP TRIGGER IF EXISTS tr_users_set_updated_at ON users;
DROP INDEX IF EXISTS ux_users_email;
DROP INDEX IF EXISTS ux_users_uuid;
DROP TABLE IF EXISTS users;
DROP FUNCTION IF EXISTS trigger_set_updated_at();

