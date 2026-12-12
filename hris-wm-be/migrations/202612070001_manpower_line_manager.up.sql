DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key='manpower.create');
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key='line_manager' AND p.permission_key IN ('manpower.create','manpower.read_own')
ON CONFLICT DO NOTHING;
