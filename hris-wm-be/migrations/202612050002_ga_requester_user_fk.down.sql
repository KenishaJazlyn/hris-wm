ALTER TABLE ga_requests ADD COLUMN IF NOT EXISTS requester_name text NOT NULL DEFAULT '';
UPDATE ga_requests r SET requester_name=u.name FROM users u WHERE u.id=r.owner_id;
