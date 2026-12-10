CREATE TABLE attendance_correction_events (
 id text PRIMARY KEY,
 correction_id text NOT NULL REFERENCES attendance_corrections(id),
 actor_id text NOT NULL REFERENCES users(id),
 action text NOT NULL CHECK(action IN ('Requested','Approved','Rejected')),
 from_status text,
 to_status text NOT NULL,
 note text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX attendance_correction_events_request_idx ON attendance_correction_events(correction_id,created_at);
INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note,created_at)
SELECT md5(x.id||':requested'),x.id,x.employee_id,'Requested',NULL,'Pending',x.reason,x.created_at FROM attendance_corrections x;
INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note,created_at)
SELECT md5(x.id||':decision'),x.id,x.reviewer_id,x.status,'Pending',x.status,COALESCE(x.review_note,''),x.reviewed_at
FROM attendance_corrections x WHERE x.status IN ('Approved','Rejected') AND x.reviewer_id IS NOT NULL AND x.reviewed_at IS NOT NULL;
