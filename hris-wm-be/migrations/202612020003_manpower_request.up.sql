CREATE TABLE manpower_requests (
  id text PRIMARY KEY,
  request_number text NOT NULL UNIQUE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  hiring_manager_name text NOT NULL,
  hiring_manager_email text NOT NULL,
  division text NOT NULL,
  position text NOT NULL,
  branch_id text REFERENCES branches(id) ON DELETE RESTRICT,
  headcount integer NOT NULL CHECK (headcount > 0),
  job_type text NOT NULL CHECK (job_type IN ('Full-time','Part-time','Freelance','Intern')),
  urgency text NOT NULL CHECK (urgency IN ('P0','P1','P2')),
  reason text NOT NULL CHECK (reason IN ('Additional','Replacement')),
  required_qualification text NOT NULL,
  additional_qualification text NOT NULL DEFAULT '',
  responsibility text NOT NULL DEFAULT '',
  approval_status text NOT NULL CHECK (approval_status IN ('Draft','Submitted','Under Review','Need Revision','Approved','Rejected')),
  recruitment_status text NOT NULL CHECK (recruitment_status IN ('Open','Hold','Closed')),
  recruitment_stage text NOT NULL CHECK (recruitment_stage IN ('Sourcing','HR Interview','User Interview','Offering','Hired')),
  close_reason text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  submitted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX manpower_owner_idx ON manpower_requests(owner_id, updated_at DESC);
CREATE INDEX manpower_queue_idx ON manpower_requests(approval_status, urgency, submitted_at);
CREATE TABLE manpower_events (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES manpower_requests(id) ON DELETE CASCADE,
  actor_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  event_type text NOT NULL,
  from_value text NOT NULL DEFAULT '',
  to_value text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX manpower_events_request_idx ON manpower_events(request_id, created_at DESC);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_manpower_create','manpower.create','Create own manpower requests.'),
 ('perm_manpower_read_own','manpower.read_own','Read own manpower requests.'),
 ('perm_manpower_read_queue','manpower.read_queue','Read manpower review queue.'),
 ('perm_manpower_review','manpower.review','Review manpower approval.'),
 ('perm_manpower_progress','manpower.progress','Advance manpower recruitment stage.'),
 ('perm_manpower_hold','manpower.hold','Hold and continue manpower position.'),
 ('perm_manpower_close','manpower.close','Close manpower position.')
ON CONFLICT (permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='employee' AND p.permission_key IN ('manpower.create','manpower.read_own');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='hr_staff' AND p.permission_key IN ('manpower.read_queue','manpower.review','manpower.progress','manpower.hold','manpower.close');
