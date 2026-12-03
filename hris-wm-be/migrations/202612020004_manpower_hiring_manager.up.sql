ALTER TABLE manpower_requests ADD COLUMN hiring_manager_id text REFERENCES users(id) ON DELETE RESTRICT;
