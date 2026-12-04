CREATE TABLE ga_requests (
  id text PRIMARY KEY,
  request_number text NOT NULL UNIQUE,
  owner_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  branch_id text NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
  request_type text NOT NULL CHECK (request_type IN ('Goods','Damage')),
  urgency text NOT NULL CHECK (urgency IN ('P0','P1','P2')),
  item_name text NOT NULL,
  quantity integer NOT NULL CHECK (quantity > 0),
  description text NOT NULL,
  status text NOT NULL CHECK (status IN ('Submitted','Under Review','Need Revision','Approved','Rejected','Completed')),
  version integer NOT NULL DEFAULT 1,
  submitted_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE ga_attachments (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES ga_requests(id) ON DELETE RESTRICT,
  object_key text NOT NULL,
  original_name text NOT NULL,
  content_type text NOT NULL,
  size_bytes bigint NOT NULL CHECK (size_bytes > 0),
  uploaded_by text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE ga_events (
  id text PRIMARY KEY,
  request_id text NOT NULL REFERENCES ga_requests(id) ON DELETE RESTRICT,
  actor_id text NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  action text NOT NULL,
  from_status text,
  to_status text NOT NULL,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ga_owner_idx ON ga_requests(owner_id, submitted_at DESC);
CREATE INDEX ga_queue_idx ON ga_requests(status, urgency, submitted_at ASC);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_ga_create','ga.create','Create General Affairs requests.'),
 ('perm_ga_queue','ga.read_queue','Read General Affairs review queue.'),
 ('perm_ga_review','ga.review','Review General Affairs requests.'),
 ('perm_ga_read_own','ga.read_own','Read own General Affairs requests.')
ON CONFLICT (permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('employee','hr_staff','ga_staff','line_manager','superadmin')
 AND p.permission_key IN ('ga.create','ga.read_own') ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('ga_staff','superadmin')
 AND p.permission_key IN ('ga.read_queue','ga.review') ON CONFLICT DO NOTHING;
