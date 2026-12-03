CREATE TABLE wegrow_activities (
  id text PRIMARY KEY,
  name text NOT NULL UNIQUE,
  category text NOT NULL CHECK (category IN ('Do More','Be More','Get More')),
  unit text NOT NULL,
  description text NOT NULL DEFAULT '',
  evidence_requirements text NOT NULL DEFAULT '',
  mode text NOT NULL CHECK (mode IN ('Manual','Automatic')),
  active boolean NOT NULL DEFAULT true,
  created_by text REFERENCES users(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE wegrow_rule_versions (
  id text PRIMARY KEY,
  activity_id text NOT NULL REFERENCES wegrow_activities(id) ON DELETE RESTRICT,
  version integer NOT NULL,
  seeds_rate numeric(12,2) NOT NULL CHECK (seeds_rate >= 0),
  effective_from timestamptz NOT NULL DEFAULT now(),
  created_by text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  UNIQUE(activity_id, version)
);
CREATE TABLE wegrow_submissions (
  id text PRIMARY KEY,
  activity_id text NOT NULL REFERENCES wegrow_activities(id) ON DELETE RESTRICT,
  rule_version_id text NOT NULL REFERENCES wegrow_rule_versions(id) ON DELETE RESTRICT,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  quantity numeric(12,2) NOT NULL CHECK (quantity > 0),
  rate_snapshot numeric(12,2) NOT NULL CHECK (rate_snapshot >= 0),
  potential_seeds numeric(14,2) NOT NULL CHECK (potential_seeds >= 0),
  period_key text NOT NULL,
  status text NOT NULL CHECK (status IN ('Pending','Need Revision','Approved','Rejected')),
  evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
  note text NOT NULL DEFAULT '',
  idempotency_key text NOT NULL,
  version integer NOT NULL DEFAULT 1,
  submitted_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(owner_id, idempotency_key)
);
CREATE TABLE wegrow_events (
  id text PRIMARY KEY,
  submission_id text NOT NULL REFERENCES wegrow_submissions(id) ON DELETE RESTRICT,
  actor_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  action text NOT NULL,
  from_status text,
  to_status text,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE wegrow_seed_credits (
  submission_id text PRIMARY KEY REFERENCES wegrow_submissions(id) ON DELETE RESTRICT,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  seeds numeric(14,2) NOT NULL CHECK (seeds >= 0),
  credited_at timestamptz NOT NULL DEFAULT now(),
  credited_by text NOT NULL REFERENCES users(id) ON DELETE RESTRICT
);
CREATE INDEX wegrow_submission_owner_idx ON wegrow_submissions(owner_id, submitted_at DESC);
CREATE INDEX wegrow_submission_status_idx ON wegrow_submissions(status, submitted_at ASC);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_wegrow_configure','wegrow.configure','Configure WeGrow activities and Seeds rules.'),
 ('perm_wegrow_queue','wegrow.read_verification_queue','Read WeGrow verification queue.'),
 ('perm_wegrow_verify','wegrow.verify','Verify WeGrow submissions and credit Seeds.')
ON CONFLICT (permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='hr_staff' AND p.permission_key IN ('wegrow.configure','wegrow.read_verification_queue','wegrow.verify')
 ON CONFLICT DO NOTHING;
INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by)
SELECT 'wg-weight-management','Weight Management','Be More','activity','Weight Management activity.','Upload evidence of the activity.','Manual',u.id FROM users u WHERE u.system_managed=true
ON CONFLICT (id) DO NOTHING;
INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by)
SELECT 'wg-weight-management-v1','wg-weight-management',1,10,u.id FROM users u WHERE u.system_managed=true
ON CONFLICT (id) DO NOTHING;
INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by)
SELECT 'wg-daily-drill','Daily Drill','Do More','activity','Daily Drill; automatic integration planned.','Integration source required.','Automatic',u.id FROM users u WHERE u.system_managed=true
ON CONFLICT (id) DO NOTHING;
INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by)
SELECT 'wg-daily-drill-v1','wg-daily-drill',1,0,u.id FROM users u WHERE u.system_managed=true
ON CONFLICT (id) DO NOTHING;
