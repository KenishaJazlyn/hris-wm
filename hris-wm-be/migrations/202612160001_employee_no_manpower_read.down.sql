INSERT INTO role_permissions(role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key = 'employee'
  AND p.permission_key = 'manpower.read_own'
ON CONFLICT DO NOTHING;
