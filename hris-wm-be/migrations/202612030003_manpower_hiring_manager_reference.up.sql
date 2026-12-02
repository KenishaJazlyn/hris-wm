-- Legacy requests predate user-linked hiring managers. Use the request owner
-- as the only reliable account reference when no manager ID was stored.
UPDATE manpower_requests SET hiring_manager_id=owner_id WHERE hiring_manager_id IS NULL;
-- The prior migration already adds this FK on fresh databases. Keep this
-- migration compatible with databases where that constraint is present.
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conrelid = 'manpower_requests'::regclass
      AND conname = 'manpower_requests_hiring_manager_id_fkey'
  ) THEN
    ALTER TABLE manpower_requests
      ADD CONSTRAINT manpower_requests_hiring_manager_id_fkey
      FOREIGN KEY (hiring_manager_id) REFERENCES users(id) ON DELETE RESTRICT;
  END IF;
END $$;
ALTER TABLE manpower_requests RENAME COLUMN hiring_manager_email TO google_meet_email;
ALTER TABLE manpower_requests DROP COLUMN hiring_manager_name;
