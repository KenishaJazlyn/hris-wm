DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id FROM permissions
  WHERE permission_key IN ('system.shifts.view','system.shifts.create','system.shifts.edit')
);
DELETE FROM permissions
WHERE permission_key IN ('system.shifts.view','system.shifts.create','system.shifts.edit');
