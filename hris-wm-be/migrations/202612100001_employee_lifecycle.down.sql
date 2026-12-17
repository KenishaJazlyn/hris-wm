DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key IN ('directory.employees.transfer_branch','directory.employees.resign','directory.employees.delete'));
DELETE FROM permissions WHERE permission_key IN ('directory.employees.transfer_branch','directory.employees.resign','directory.employees.delete');
DROP TABLE IF EXISTS employee_directory_events;
DROP TABLE IF EXISTS employee_branch_transfers;
DROP TABLE IF EXISTS employee_code_sequences;
DROP INDEX IF EXISTS employee_directory_nik_unique;
DROP INDEX IF EXISTS employee_directory_email_unique;
ALTER TABLE employee_directory DROP COLUMN IF EXISTS deleted_at, DROP COLUMN IF EXISTS scheduled_employment_status, DROP COLUMN IF EXISTS resignation_by, DROP COLUMN IF EXISTS resignation_reason, DROP COLUMN IF EXISTS resignation_date;
