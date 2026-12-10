INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('admin','superadmin')
  AND p.permission_key IN ('attendance.review','attendance.manage')
ON CONFLICT DO NOTHING;
