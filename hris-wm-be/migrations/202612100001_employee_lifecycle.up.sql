ALTER TABLE employee_directory
  ADD COLUMN resignation_date date,
  ADD COLUMN resignation_reason text NOT NULL DEFAULT '',
  ADD COLUMN resignation_by text REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN scheduled_employment_status text CHECK (scheduled_employment_status IN ('Inactive','Resigned')),
  ADD COLUMN deleted_at timestamptz;
CREATE UNIQUE INDEX employee_directory_email_unique ON employee_directory(lower(email)) WHERE email<>'' AND deleted_at IS NULL;
CREATE UNIQUE INDEX employee_directory_nik_unique ON employee_directory((identity->>'nik')) WHERE COALESCE(identity->>'nik','')<>'' AND deleted_at IS NULL;

CREATE TABLE employee_code_sequences (
  sequence_key text PRIMARY KEY,
  next_value integer NOT NULL DEFAULT 0
);

CREATE TABLE employee_branch_transfers (
  id text PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  from_branch_id text NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
  to_branch_id text NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
  effective_date date NOT NULL,
  reason text NOT NULL,
  status text NOT NULL DEFAULT 'Scheduled' CHECK(status IN ('Scheduled','Applied','Cancelled')),
  created_by text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  applied_at timestamptz,
  CHECK(from_branch_id <> to_branch_id)
);
CREATE INDEX employee_branch_transfers_due_idx ON employee_branch_transfers(effective_date) WHERE status='Scheduled';

CREATE TABLE employee_directory_events (
  id text PRIMARY KEY,
  employee_id text NOT NULL REFERENCES employee_directory(id) ON DELETE RESTRICT,
  actor_id text REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL,
  details jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX employee_directory_events_employee_idx ON employee_directory_events(employee_id,created_at DESC);

INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_directory_transfer','directory.employees.transfer_branch','Schedule employee branch transfers.'),
 ('perm_directory_resign','directory.employees.resign','Record employee resignation.'),
 ('perm_directory_delete','directory.employees.delete','Soft-delete resigned employees.')
ON CONFLICT(permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('superadmin','hr_staff') AND p.permission_key IN ('directory.employees.transfer_branch','directory.employees.resign','directory.employees.delete')
ON CONFLICT DO NOTHING;
