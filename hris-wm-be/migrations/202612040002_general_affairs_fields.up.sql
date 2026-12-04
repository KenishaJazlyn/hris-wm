ALTER TABLE ga_requests
  ADD COLUMN IF NOT EXISTS requester_name text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS requester_position text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS brand_preference text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS request_reason text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS reference_url text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS damage_type text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS operational_status text NOT NULL DEFAULT 'Not Started',
  ADD COLUMN IF NOT EXISTS idempotency_key text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS ga_owner_idempotency_uq ON ga_requests(owner_id,idempotency_key) WHERE idempotency_key <> '';
