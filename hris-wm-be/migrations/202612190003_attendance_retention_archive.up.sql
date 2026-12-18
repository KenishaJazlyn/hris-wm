CREATE TABLE IF NOT EXISTS attendance_events_archive (
 id text PRIMARY KEY,
 employee_id text NOT NULL,
 work_date date NOT NULL,
 event_type text NOT NULL,
 occurred_at timestamptz NOT NULL,
 branch_id text NOT NULL,
 distance_m integer NOT NULL,
 accuracy_m double precision NOT NULL,
 request_key text NOT NULL,
 archived_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS attendance_events_archive_day_idx ON attendance_events_archive(work_date, employee_id);

CREATE TABLE IF NOT EXISTS attendance_corrections_archive (
 id text PRIMARY KEY,
 employee_id text NOT NULL,
 work_date date NOT NULL,
 event_type text NOT NULL,
 requested_time time NOT NULL,
 reason text NOT NULL,
 status text NOT NULL,
 reviewer_id text,
 review_note text,
 reviewed_at timestamptz,
 version integer NOT NULL,
 created_at timestamptz NOT NULL,
 archived_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS attendance_corrections_archive_day_idx ON attendance_corrections_archive(work_date, employee_id);

CREATE TABLE IF NOT EXISTS attendance_correction_events_archive (
 id text PRIMARY KEY,
 correction_id text NOT NULL,
 actor_id text NOT NULL,
 action text NOT NULL,
 from_status text,
 to_status text NOT NULL,
 note text NOT NULL,
 created_at timestamptz NOT NULL,
 archived_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS attendance_correction_events_archive_req_idx ON attendance_correction_events_archive(correction_id, created_at);
