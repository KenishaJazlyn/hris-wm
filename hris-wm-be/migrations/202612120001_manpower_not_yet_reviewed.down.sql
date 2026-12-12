ALTER TABLE manpower_requests DROP CONSTRAINT manpower_requests_approval_status_check;

UPDATE manpower_requests
SET approval_status = 'Submitted'
WHERE approval_status = 'Not Yet Reviewed';

UPDATE manpower_events
SET from_value = CASE WHEN from_value = 'Not Yet Reviewed' THEN 'Submitted' ELSE from_value END,
    to_value = CASE WHEN to_value = 'Not Yet Reviewed' THEN 'Submitted' ELSE to_value END
WHERE from_value = 'Not Yet Reviewed' OR to_value = 'Not Yet Reviewed';

ALTER TABLE manpower_requests ADD CONSTRAINT manpower_requests_approval_status_check
CHECK (approval_status IN ('Draft','Submitted','Under Review','Need Revision','Approved','Rejected'));
