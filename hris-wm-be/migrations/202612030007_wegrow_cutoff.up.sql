CREATE TABLE wegrow_settings (
  setting_key text PRIMARY KEY,
  cutoff_day integer NOT NULL CHECK (cutoff_day BETWEEN 1 AND 31),
  updated_by text REFERENCES users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
