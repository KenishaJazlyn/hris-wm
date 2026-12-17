ALTER TABLE manpower_requests DROP CONSTRAINT manpower_requests_recruitment_status_check;
ALTER TABLE manpower_requests ADD CONSTRAINT manpower_requests_recruitment_status_check CHECK (recruitment_status IN ('Open','Hold','Closed','Success','Rejected'));
