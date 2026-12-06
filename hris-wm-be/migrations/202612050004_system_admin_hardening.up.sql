ALTER TABLE audit_events
  ADD COLUMN IF NOT EXISTS module text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS before_data jsonb,
  ADD COLUMN IF NOT EXISTS after_data jsonb;

INSERT INTO permissions(id, permission_key, description) VALUES
 ('perm_branch_read','branch.read','View branch master data.'),
 ('perm_user_read','user.read','View employee accounts.'),
 ('perm_role_read','role.read','View roles and assignments.'),
 ('perm_audit_read','audit.read','Read audit trail.')
ON CONFLICT(permission_key) DO NOTHING;

INSERT INTO role_permissions(role_id, permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='superadmin'
   AND p.permission_key IN ('branch.read','user.read','role.read','audit.read')
 ON CONFLICT (role_id, permission_id) DO NOTHING;
