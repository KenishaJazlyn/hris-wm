UPDATE manpower_requests SET approval_status='Not Yet Reviewed' WHERE approval_status='Under Review';
UPDATE manpower_events SET from_value='Not Yet Reviewed' WHERE event_type='approval' AND from_value='Under Review';
UPDATE manpower_events SET to_value='Not Yet Reviewed' WHERE event_type='approval' AND to_value='Under Review';
