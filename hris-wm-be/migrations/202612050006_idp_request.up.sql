CREATE TABLE idp_requests (
  id text PRIMARY KEY,
  request_number text NOT NULL UNIQUE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  title text NOT NULL,
  provider text NOT NULL,
  training_date date NOT NULL,
  training_url text NOT NULL DEFAULT '',
  purpose text NOT NULL,
  training_cost numeric(14,2) NOT NULL DEFAULT 0 CHECK (training_cost >= 0),
  transport_cost numeric(14,2) NOT NULL DEFAULT 0 CHECK (transport_cost >= 0),
  accommodation_cost numeric(14,2) NOT NULL DEFAULT 0 CHECK (accommodation_cost >= 0),
  total_cost numeric(14,2) NOT NULL DEFAULT 0 CHECK (total_cost >= 0),
  status text NOT NULL CHECK (status IN ('Draft','Submitted','Under Review','Need Revision','Approved','Rejected')),
  note text NOT NULL DEFAULT '',
  idempotency_key text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  submitted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(owner_id, idempotency_key)
);
CREATE TABLE idp_events (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES idp_requests(id) ON DELETE RESTRICT,
  actor_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  action text NOT NULL,
  from_status text,
  to_status text NOT NULL,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idp_owner_idx ON idp_requests(owner_id, updated_at DESC);
CREATE INDEX idp_queue_idx ON idp_requests(status, submitted_at ASC);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_idp_create','idp.create','Create Individual Development Plan requests.'),
 ('perm_idp_read_own','idp.read_own','Read own IDP requests.'),
 ('perm_idp_queue','idp.read_queue','Read IDP review queue.'),
 ('perm_idp_review','idp.review','Review IDP requests.')
ON CONFLICT(permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('employee','hr_staff','ga_staff','line_manager','superadmin')
 AND p.permission_key IN ('idp.create','idp.read_own') ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('hr_staff','superadmin')
 AND p.permission_key IN ('idp.read_queue','idp.review') ON CONFLICT DO NOTHING;
