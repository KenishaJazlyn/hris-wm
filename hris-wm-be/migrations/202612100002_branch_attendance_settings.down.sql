DROP INDEX IF EXISTS branches_name_unique_ci;
ALTER TABLE attendance_shifts DROP COLUMN IF EXISTS source;
ALTER TABLE branches DROP CONSTRAINT IF EXISTS branches_fixed_schedule_valid;
ALTER TABLE branches DROP COLUMN IF EXISTS fixed_effective_date, DROP COLUMN IF EXISTS fixed_days, DROP COLUMN IF EXISTS fixed_end, DROP COLUMN IF EXISTS fixed_start, DROP COLUMN IF EXISTS schedule_type, DROP COLUMN IF EXISTS description;
