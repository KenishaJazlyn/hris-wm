DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key='directory.employees.export_private');
DELETE FROM permissions WHERE permission_key='directory.employees.export_private';
