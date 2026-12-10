ALTER TABLE user_auth ADD COLUMN must_change_password boolean NOT NULL DEFAULT false;
ALTER TABLE user_auth ADD COLUMN temporary_expires_at timestamptz;
ALTER TABLE users ADD COLUMN activation_status text NOT NULL DEFAULT 'complete' CHECK (activation_status IN ('complete','pending','sent','failed'));
