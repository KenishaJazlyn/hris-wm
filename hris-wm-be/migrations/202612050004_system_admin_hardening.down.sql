DROP TRIGGER IF EXISTS user_roles_employee_baseline ON user_roles;
DROP FUNCTION IF EXISTS enforce_employee_baseline();
ALTER TABLE audit_events DROP COLUMN IF EXISTS module, DROP COLUMN IF EXISTS before_data, DROP COLUMN IF EXISTS after_data;
DELETE FROM permissions WHERE permission_key IN ('branch.read','user.read','role.read');
