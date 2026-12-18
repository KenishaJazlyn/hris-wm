DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key = 'attendance.export');

DELETE FROM permissions WHERE permission_key = 'attendance.export';
