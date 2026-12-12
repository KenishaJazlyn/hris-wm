CREATE TABLE login_rate_limits (
  client_hash text PRIMARY KEY,
  attempts integer NOT NULL,
  window_expires_at timestamptz NOT NULL
);
CREATE INDEX login_rate_limits_expires_idx ON login_rate_limits(window_expires_at);
