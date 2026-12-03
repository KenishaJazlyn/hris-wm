DROP TABLE IF EXISTS manpower_events;
DROP TABLE IF EXISTS manpower_requests;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key LIKE 'manpower.%');
DELETE FROM permissions WHERE permission_key LIKE 'manpower.%';
