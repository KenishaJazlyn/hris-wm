DROP VIEW attendance_effective_shifts;
DROP TABLE attendance_published_shifts;
ALTER TABLE attendance_shift_periods DROP COLUMN published_version;
