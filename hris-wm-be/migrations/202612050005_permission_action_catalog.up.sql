INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_branch_view','branch.view','View branches.'),
 ('perm_branch_create','branch.create','Create branches.'),
 ('perm_branch_edit','branch.edit','Edit branches.'),
 ('perm_branch_deactivate','branch.deactivate','Activate or deactivate branches.'),
 ('perm_user_view','user.view','View users.'),
 ('perm_user_create','user.create','Create users.'),
 ('perm_user_edit','user.edit','Edit users.'),
 ('perm_user_deactivate','user.deactivate','Activate or deactivate users.'),
 ('perm_user_assign','user.assign','Assign roles to users.'),
 ('perm_role_view','role.view','View roles.'),
 ('perm_role_create','role.create','Create custom roles.'),
 ('perm_role_edit','role.edit','Edit custom roles.'),
 ('perm_permission_configure','permission.configure_matrix','Configure permission matrix.'),
 ('perm_audit_view','audit.view','View audit trail.'),
 ('perm_audit_export','audit.export','Export audit trail.')
ON CONFLICT(permission_key) DO NOTHING;
