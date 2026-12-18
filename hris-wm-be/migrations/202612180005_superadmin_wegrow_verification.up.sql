INSERT INTO role_permissions(role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key = 'superadmin'
  AND p.permission_key IN ('wegrow.configure', 'wegrow.read_verification_queue', 'wegrow.verify')
ON CONFLICT DO NOTHING;
