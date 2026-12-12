ALTER TABLE users DROP COLUMN IF EXISTS activation_status;
ALTER TABLE user_auth DROP COLUMN IF EXISTS temporary_expires_at, DROP COLUMN IF EXISTS must_change_password;
