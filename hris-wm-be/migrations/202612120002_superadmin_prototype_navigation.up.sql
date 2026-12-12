INSERT INTO role_permissions(role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key = 'superadmin'
  AND p.permission_key IN ('manpower.read_own', 'manpower.read_queue', 'manpower.review', 'attendance.read_own', 'programs.wegrow.read')
ON CONFLICT DO NOTHING;
