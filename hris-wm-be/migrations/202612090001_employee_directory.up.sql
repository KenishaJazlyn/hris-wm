CREATE TABLE employee_directory (
  id text PRIMARY KEY,
  linked_user_id text UNIQUE REFERENCES users(id) ON DELETE SET NULL,
  employee_code text NOT NULL UNIQUE,
  full_name text NOT NULL,
  email text NOT NULL DEFAULT '',
  department text NOT NULL DEFAULT '',
  branch_id text REFERENCES branches(id) ON DELETE RESTRICT,
  position text NOT NULL DEFAULT '',
  employment_type text NOT NULL DEFAULT 'Permanent' CHECK(employment_type IN ('Permanent','Contract','Intern')),
  employment_status text NOT NULL DEFAULT 'Active' CHECK(employment_status IN ('Active','Inactive','Resigned')),
  join_date date,
  contract_end date,
  manager_id text REFERENCES employee_directory(id) ON DELETE SET NULL,
  personal jsonb NOT NULL DEFAULT '{}'::jsonb,
  identity jsonb NOT NULL DEFAULT '{}'::jsonb,
  payroll jsonb NOT NULL DEFAULT '{}'::jsonb,
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK(manager_id IS NULL OR manager_id <> id)
);
CREATE INDEX employee_directory_search_idx ON employee_directory USING gin (to_tsvector('simple', employee_code || ' ' || full_name || ' ' || email || ' ' || position || ' ' || department));
CREATE INDEX employee_directory_branch_status_idx ON employee_directory(branch_id,employment_status);

INSERT INTO employee_directory(id,linked_user_id,employee_code,full_name,email,department,branch_id,employment_status)
SELECT 'emp-'||u.id,u.id,'EMP-'||upper(substr(md5(u.id),1,8)),u.name,u.email,u.department,u.branch_id,
 CASE WHEN u.status='Active' THEN 'Active' ELSE 'Inactive' END
FROM users u WHERE u.system_managed=false
ON CONFLICT(linked_user_id) DO NOTHING;

INSERT INTO permissions(id,permission_key,description) VALUES
 ('perm_directory_read','directory.employees.read','View employee directory.'),
 ('perm_directory_create','directory.employees.create','Create employee records.'),
 ('perm_directory_edit','directory.employees.edit','Edit employee records.'),
 ('perm_directory_import','directory.employees.import','Import employee records.'),
 ('perm_directory_export','directory.employees.export','Export permitted employee fields.'),
 ('perm_directory_personal','directory.employees.view_personal','View personal employee information.'),
 ('perm_directory_identity','directory.employees.view_identity','View identity information.'),
 ('perm_directory_payroll','directory.employees.view_payroll','View payroll information.')
ON CONFLICT(permission_key) DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
WHERE r.role_key IN ('superadmin','hr_staff') AND p.permission_key LIKE 'directory.employees.%'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.permission_key='directory.employees.read'
WHERE r.role_key='employee' ON CONFLICT DO NOTHING;
