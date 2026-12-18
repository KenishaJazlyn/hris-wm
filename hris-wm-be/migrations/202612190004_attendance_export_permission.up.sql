INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_attendance_export','attendance.export','Export monthly attendance report CSV.')
ON CONFLICT (permission_key) DO NOTHING;

INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('hr_staff','superadmin') AND p.permission_key = 'attendance.export'
 ON CONFLICT DO NOTHING;
