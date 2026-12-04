DROP INDEX IF EXISTS ga_owner_idempotency_uq;
ALTER TABLE ga_requests DROP COLUMN IF EXISTS requester_name, DROP COLUMN IF EXISTS requester_position, DROP COLUMN IF EXISTS brand_preference, DROP COLUMN IF EXISTS request_reason, DROP COLUMN IF EXISTS reference_url, DROP COLUMN IF EXISTS damage_type, DROP COLUMN IF EXISTS operational_status, DROP COLUMN IF EXISTS idempotency_key;
