-- Canonical WeGrow statuses: Pending verification, Approved · Points credited, Need Revision, Rejected
ALTER TABLE wegrow_submissions DROP CONSTRAINT IF EXISTS wegrow_submissions_status_check;

UPDATE wegrow_submissions SET status = 'Pending verification' WHERE status = 'Pending';
UPDATE wegrow_submissions SET status = 'Approved · Points credited' WHERE status = 'Approved';

UPDATE wegrow_events SET from_status = 'Pending verification' WHERE from_status = 'Pending';
UPDATE wegrow_events SET from_status = 'Approved · Points credited' WHERE from_status = 'Approved';
UPDATE wegrow_events SET to_status = 'Pending verification' WHERE to_status = 'Pending';
UPDATE wegrow_events SET to_status = 'Approved · Points credited' WHERE to_status = 'Approved';

ALTER TABLE wegrow_submissions
  ADD CONSTRAINT wegrow_submissions_status_check
  CHECK (status IN ('Pending verification','Approved · Points credited','Need Revision','Rejected'));

-- Canonical Manpower statuses:
-- approval_status: Draft, Not Reviewed Yet, Need Revision, On Progress Hiring, Rejected
-- recruitment_status: On Progress Hiring, On Hold, Closed, Success, Rejected
ALTER TABLE manpower_requests DROP CONSTRAINT IF EXISTS manpower_requests_approval_status_check;
ALTER TABLE manpower_requests DROP CONSTRAINT IF EXISTS manpower_requests_recruitment_status_check;

UPDATE manpower_requests SET approval_status = 'Not Reviewed Yet' WHERE approval_status IN ('Not Yet Reviewed','Under Review','Submitted');
UPDATE manpower_requests SET approval_status = 'On Progress Hiring' WHERE approval_status = 'Approved';

UPDATE manpower_requests SET recruitment_status = 'On Progress Hiring' WHERE recruitment_status = 'Open';
UPDATE manpower_requests SET recruitment_status = 'On Hold' WHERE recruitment_status = 'Hold';

UPDATE manpower_events SET from_value = 'Not Reviewed Yet' WHERE event_type = 'approval' AND from_value IN ('Not Yet Reviewed','Under Review','Submitted');
UPDATE manpower_events SET to_value = 'Not Reviewed Yet' WHERE event_type = 'approval' AND to_value IN ('Not Yet Reviewed','Under Review','Submitted');
UPDATE manpower_events SET from_value = 'On Progress Hiring' WHERE event_type = 'approval' AND from_value = 'Approved';
UPDATE manpower_events SET to_value = 'On Progress Hiring' WHERE event_type = 'approval' AND to_value = 'Approved';

UPDATE manpower_events SET from_value = 'On Progress Hiring' WHERE event_type <> 'approval' AND from_value = 'Open';
UPDATE manpower_events SET to_value = 'On Progress Hiring' WHERE event_type <> 'approval' AND to_value = 'Open';
UPDATE manpower_events SET from_value = 'On Hold' WHERE event_type <> 'approval' AND from_value = 'Hold';
UPDATE manpower_events SET to_value = 'On Hold' WHERE event_type <> 'approval' AND to_value = 'Hold';

ALTER TABLE manpower_requests
  ADD CONSTRAINT manpower_requests_approval_status_check
  CHECK (approval_status IN ('Draft','Not Reviewed Yet','Need Revision','On Progress Hiring','Rejected'));

ALTER TABLE manpower_requests
  ADD CONSTRAINT manpower_requests_recruitment_status_check
  CHECK (recruitment_status IN ('On Progress Hiring','On Hold','Closed','Success','Rejected'));
