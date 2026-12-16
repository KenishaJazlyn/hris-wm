DELETE FROM role_permissions
WHERE role_id = (SELECT id FROM roles WHERE role_key = 'employee')
  AND permission_id = (SELECT id FROM permissions WHERE permission_key = 'manpower.read_own');
