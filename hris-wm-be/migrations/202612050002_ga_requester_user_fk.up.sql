-- Requester name is derived from users.name through owner_id, so it is not duplicated here.
ALTER TABLE ga_requests DROP COLUMN IF EXISTS requester_name;
