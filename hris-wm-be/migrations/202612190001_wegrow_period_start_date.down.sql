ALTER TABLE wegrow_period_schedules
  DROP CONSTRAINT IF EXISTS wegrow_period_schedules_start_date_key;

ALTER TABLE wegrow_period_schedules
  DROP COLUMN IF EXISTS start_date;
