DROP TABLE IF EXISTS wegrow_seed_credits;
DROP TABLE IF EXISTS wegrow_events;
DROP TABLE IF EXISTS wegrow_submissions;
DROP TABLE IF EXISTS wegrow_rule_versions;
DROP TABLE IF EXISTS wegrow_activities;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key IN ('wegrow.configure','wegrow.read_verification_queue','wegrow.verify'));
DELETE FROM permissions WHERE permission_key IN ('wegrow.configure','wegrow.read_verification_queue','wegrow.verify');
