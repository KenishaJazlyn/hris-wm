INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_system_shifts_view','system.shifts.view','View shift configuration.'),
 ('perm_system_shifts_create','system.shifts.create','Create shift types.'),
 ('perm_system_shifts_edit','system.shifts.edit','Edit shift types.')
ON CONFLICT(permission_key) DO NOTHING;

-- Match the prototype: HR manages the shift catalogue through a permission
-- set separate from monthly attendance shift management.
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key='hr_staff'
  AND p.permission_key IN ('system.shifts.view','system.shifts.create','system.shifts.edit')
ON CONFLICT DO NOTHING;

-- Match the prototype's system-admin bypass with explicit backend grants.
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id
FROM roles r CROSS JOIN permissions p
WHERE r.role_key='superadmin'
  AND p.permission_key IN ('system.shifts.view','system.shifts.create','system.shifts.edit')
ON CONFLICT DO NOTHING;
