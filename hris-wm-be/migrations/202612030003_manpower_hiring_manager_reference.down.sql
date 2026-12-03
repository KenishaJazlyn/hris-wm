ALTER TABLE manpower_requests ADD COLUMN hiring_manager_name text NOT NULL DEFAULT '';
UPDATE manpower_requests m SET hiring_manager_name=u.name FROM users u WHERE u.id=m.hiring_manager_id;
ALTER TABLE manpower_requests RENAME COLUMN google_meet_email TO hiring_manager_email;
ALTER TABLE manpower_requests ALTER COLUMN hiring_manager_id DROP NOT NULL;
