INSERT INTO permissions(id,permission_key,description)
VALUES ('perm_attendance_qr_view','attendance.qr.view','View branch attendance QR codes.')
ON CONFLICT(permission_key) DO NOTHING;

INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('hr_staff','admin','superadmin')
  AND p.permission_key='attendance.qr.view'
ON CONFLICT DO NOTHING;
