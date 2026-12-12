DELETE FROM role_permissions
WHERE role_id = (SELECT id FROM roles WHERE role_key = 'superadmin')
  AND permission_id IN (
    SELECT id FROM permissions
    WHERE permission_key IN ('manpower.read_own', 'manpower.read_queue', 'manpower.review', 'attendance.read_own', 'programs.wegrow.read')
  );
