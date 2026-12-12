CREATE TABLE attendance_shift_types (
 id text PRIMARY KEY,
 code char(1) NOT NULL UNIQUE CHECK (code ~ '^[A-Z]$' AND code NOT IN ('M','A','O')),
 name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 45),
 start_time time NOT NULL,
 end_time time NOT NULL CHECK (end_time > start_time),
 created_by text NOT NULL REFERENCES users(id),
 updated_by text NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX attendance_shift_types_name_uq ON attendance_shift_types(lower(name));
