ALTER TABLE wegrow_submissions DROP CONSTRAINT IF EXISTS wegrow_submissions_status_check;

UPDATE wegrow_submissions SET status = 'Pending' WHERE status = 'Pending verification';
UPDATE wegrow_submissions SET status = 'Approved' WHERE status = 'Approved · Points credited';

UPDATE wegrow_events SET from_status = 'Pending' WHERE from_status = 'Pending verification';
UPDATE wegrow_events SET from_status = 'Approved' WHERE from_status = 'Approved · Points credited';
UPDATE wegrow_events SET to_status = 'Pending' WHERE to_status = 'Pending verification';
UPDATE wegrow_events SET to_status = 'Approved' WHERE to_status = 'Approved · Points credited';

ALTER TABLE wegrow_submissions
  ADD CONSTRAINT wegrow_submissions_status_check
  CHECK (status IN ('Pending','Need Revision','Approved','Rejected'));

ALTER TABLE manpower_requests DROP CONSTRAINT IF EXISTS manpower_requests_approval_status_check;
ALTER TABLE manpower_requests DROP CONSTRAINT IF EXISTS manpower_requests_recruitment_status_check;

UPDATE manpower_requests SET approval_status = 'Not Yet Reviewed' WHERE approval_status = 'Not Reviewed Yet';
UPDATE manpower_requests SET approval_status = 'Approved' WHERE approval_status = 'On Progress Hiring';

UPDATE manpower_requests SET recruitment_status = 'Open' WHERE recruitment_status = 'On Progress Hiring';
UPDATE manpower_requests SET recruitment_status = 'Hold' WHERE recruitment_status = 'On Hold';

UPDATE manpower_events SET from_value = 'Not Yet Reviewed' WHERE event_type = 'approval' AND from_value = 'Not Reviewed Yet';
UPDATE manpower_events SET to_value = 'Not Yet Reviewed' WHERE event_type = 'approval' AND to_value = 'Not Reviewed Yet';
UPDATE manpower_events SET from_value = 'Approved' WHERE event_type = 'approval' AND from_value = 'On Progress Hiring';
UPDATE manpower_events SET to_value = 'Approved' WHERE event_type = 'approval' AND to_value = 'On Progress Hiring';

UPDATE manpower_events SET from_value = 'Open' WHERE event_type <> 'approval' AND from_value = 'On Progress Hiring';
UPDATE manpower_events SET to_value = 'Open' WHERE event_type <> 'approval' AND to_value = 'On Progress Hiring';
UPDATE manpower_events SET from_value = 'Hold' WHERE event_type <> 'approval' AND from_value = 'On Hold';
UPDATE manpower_events SET to_value = 'Hold' WHERE event_type <> 'approval' AND to_value = 'On Hold';

ALTER TABLE manpower_requests
  ADD CONSTRAINT manpower_requests_approval_status_check
  CHECK (approval_status IN ('Draft','Not Yet Reviewed','Under Review','Need Revision','Approved','Rejected'));

ALTER TABLE manpower_requests
  ADD CONSTRAINT manpower_requests_recruitment_status_check
  CHECK (recruitment_status IN ('Open','Hold','Closed','Success','Rejected'));
