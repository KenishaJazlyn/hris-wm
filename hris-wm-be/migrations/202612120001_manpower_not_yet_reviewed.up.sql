ALTER TABLE manpower_requests DROP CONSTRAINT manpower_requests_approval_status_check;

UPDATE manpower_requests
SET approval_status = 'Not Yet Reviewed'
WHERE approval_status = 'Submitted';

UPDATE manpower_events
SET from_value = CASE WHEN from_value = 'Submitted' THEN 'Not Yet Reviewed' ELSE from_value END,
    to_value = CASE WHEN to_value = 'Submitted' THEN 'Not Yet Reviewed' ELSE to_value END
WHERE from_value = 'Submitted' OR to_value = 'Submitted';

ALTER TABLE manpower_requests ADD CONSTRAINT manpower_requests_approval_status_check
CHECK (approval_status IN ('Draft','Not Yet Reviewed','Under Review','Need Revision','Approved','Rejected'));
