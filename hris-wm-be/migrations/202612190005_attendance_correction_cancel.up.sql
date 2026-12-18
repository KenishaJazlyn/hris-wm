ALTER TABLE attendance_corrections DROP CONSTRAINT IF EXISTS attendance_corrections_status_check;
ALTER TABLE attendance_corrections ADD CONSTRAINT attendance_corrections_status_check CHECK (status IN ('Pending','Approved','Rejected','Cancelled'));

ALTER TABLE attendance_correction_events DROP CONSTRAINT IF EXISTS attendance_correction_events_action_check;
ALTER TABLE attendance_correction_events ADD CONSTRAINT attendance_correction_events_action_check CHECK (action IN ('Requested','Approved','Rejected','Cancelled'));
