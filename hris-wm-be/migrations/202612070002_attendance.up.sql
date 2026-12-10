CREATE TABLE attendance_locations (
 branch_id text PRIMARY KEY REFERENCES branches(id), latitude double precision NOT NULL CHECK(latitude BETWEEN -90 AND 90),
 longitude double precision NOT NULL CHECK(longitude BETWEEN -180 AND 180), radius_m integer NOT NULL CHECK(radius_m BETWEEN 20 AND 2000),
 qr_token text NOT NULL UNIQUE, updated_by text NOT NULL REFERENCES users(id), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE attendance_shifts (
 id text PRIMARY KEY, employee_id text NOT NULL REFERENCES users(id), work_date date NOT NULL,
 branch_id text NOT NULL REFERENCES branches(id), start_time time, end_time time, is_off boolean NOT NULL DEFAULT false,
 version integer NOT NULL DEFAULT 1, updated_by text NOT NULL REFERENCES users(id), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(employee_id,work_date), CHECK(is_off OR (start_time IS NOT NULL AND end_time IS NOT NULL))
);
CREATE INDEX attendance_shifts_date_idx ON attendance_shifts(work_date,branch_id);
CREATE TABLE attendance_events (
 id text PRIMARY KEY, employee_id text NOT NULL REFERENCES users(id), work_date date NOT NULL,
 event_type text NOT NULL CHECK(event_type IN ('IN','OUT')), occurred_at timestamptz NOT NULL DEFAULT now(),
 branch_id text NOT NULL REFERENCES branches(id), distance_m integer NOT NULL CHECK(distance_m >= 0), accuracy_m double precision NOT NULL CHECK(accuracy_m >= 0),
 request_key text NOT NULL, UNIQUE(employee_id,request_key), UNIQUE(employee_id,work_date,event_type)
);
CREATE INDEX attendance_events_day_idx ON attendance_events(employee_id,work_date);
CREATE TABLE attendance_corrections (
 id text PRIMARY KEY, employee_id text NOT NULL REFERENCES users(id), work_date date NOT NULL,
 event_type text NOT NULL CHECK(event_type IN ('IN','OUT')), requested_time time NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason)) >= 10), status text NOT NULL DEFAULT 'Pending' CHECK(status IN ('Pending','Approved','Rejected')),
 reviewer_id text REFERENCES users(id), review_note text, reviewed_at timestamptz,
 version integer NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX attendance_corrections_open_uq ON attendance_corrections(employee_id,work_date,event_type) WHERE status IN ('Pending','Approved');
CREATE INDEX attendance_corrections_review_idx ON attendance_corrections(status,created_at);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_attendance_self','attendance.read_own','Read own attendance and shifts'),
 ('perm_attendance_clock','attendance.clock','Clock in and out'),
 ('perm_attendance_correct','attendance.correct','Request attendance correction'),
 ('perm_attendance_review','attendance.review','Review attendance corrections and logs'),
 ('perm_attendance_manage','attendance.manage','Configure branch location and shifts')
ON CONFLICT(permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('employee','hr_staff','ga_staff','line_manager') AND p.permission_key IN ('attendance.read_own','attendance.clock','attendance.correct')
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='hr_staff' AND p.permission_key IN ('attendance.review','attendance.manage')
ON CONFLICT DO NOTHING;
