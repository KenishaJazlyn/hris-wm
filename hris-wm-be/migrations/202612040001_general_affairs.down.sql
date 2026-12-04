DROP TABLE IF EXISTS ga_events, ga_attachments, ga_requests;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key LIKE 'ga.%');
DELETE FROM permissions WHERE permission_key LIKE 'ga.%';
