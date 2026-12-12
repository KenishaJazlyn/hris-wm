DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key LIKE 'directory.employees.%');
DELETE FROM permissions WHERE permission_key LIKE 'directory.employees.%';
DROP TABLE employee_directory;
