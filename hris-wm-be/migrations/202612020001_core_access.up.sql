CREATE TABLE branches (
  id text PRIMARY KEY,
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  status text NOT NULL CHECK (status IN ('Active','Inactive')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
  id text PRIMARY KEY,
  name text NOT NULL,
  email text NOT NULL,
  department text NOT NULL DEFAULT '',
  branch_id text REFERENCES branches(id) ON DELETE RESTRICT,
  status text NOT NULL CHECK (status IN ('Active','Inactive')),
  system_managed boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_normalized_uq ON users (lower(email));

CREATE TABLE user_auth (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  password_hash text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE roles (
  id text PRIMARY KEY,
  role_key text NOT NULL UNIQUE,
  name text NOT NULL UNIQUE,
  description text NOT NULL DEFAULT '',
  is_system_default boolean NOT NULL DEFAULT false,
  is_assignable boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE permissions (
  id text PRIMARY KEY,
  permission_key text NOT NULL UNIQUE,
  description text NOT NULL DEFAULT ''
);
CREATE TABLE role_permissions (
  role_id text NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  permission_id text NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
  PRIMARY KEY(role_id, permission_id)
);
CREATE TABLE user_roles (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role_id text NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
  assigned_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(user_id, role_id)
);
CREATE TABLE sessions (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  session_id text NOT NULL UNIQUE,
  refresh_jti_hash text NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);

INSERT INTO roles(id,role_key,name,description,is_system_default,is_assignable) VALUES
 ('role_employee','employee','Employee','Baseline employee access.',true,true),
 ('role_hr_staff','hr_staff','HR Staff','HR workflow access when permissions are assigned.',true,true),
 ('role_ga_staff','ga_staff','GA Staff','GA workflow access when permissions are assigned.',true,true),
 ('role_line_manager','line_manager','Line Manager','Line manager access when permissions are assigned.',true,true),
 ('role_superadmin','superadmin','Superadmin','System managed administrator.',true,false);
INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_workspace','workspace.access','Access the People Space workspace.'),
 ('perm_home','home.view','View the workspace home.'),
 ('perm_profile','profile.read_self','View own profile.'),
 ('perm_services','employee.services.read','Browse employee services.'),
 ('perm_requests','requests.read_own','View own requests.'),
 ('perm_referrals','referrals.read_own','View own referrals.'),
 ('perm_wegrow','programs.wegrow.read','View WeGrow employee program.'),
 ('perm_hr_review','hr.review','Access HR review navigation.'),
 ('perm_ga_review','ga.review','Access GA review navigation.'),
 ('perm_branch_manage','branch.manage','Manage branch master data.'),
 ('perm_user_manage','user.manage','Manage employee accounts.'),
 ('perm_role_manage','role.manage','Manage roles and assignments.'),
 ('perm_permission_manage','permission.configure','Configure role permissions.'),
 ('perm_audit_read','audit.read','Read audit trail.');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key IN ('employee','hr_staff','ga_staff','line_manager','superadmin')
 AND p.permission_key IN ('workspace.access','home.view','profile.read_self');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='employee' AND p.permission_key IN ('employee.services.read','requests.read_own','referrals.read_own','programs.wegrow.read');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='hr_staff' AND p.permission_key='hr.review';
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='ga_staff' AND p.permission_key='ga.review';
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE r.role_key='superadmin' AND p.permission_key IN ('branch.manage','user.manage','role.manage','permission.configure','audit.read');
