DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE permission_key LIKE 'attendance.%');
DELETE FROM permissions WHERE permission_key LIKE 'attendance.%';
DROP TABLE attendance_corrections;
DROP TABLE attendance_events;
DROP TABLE attendance_shifts;
DROP TABLE attendance_locations;
