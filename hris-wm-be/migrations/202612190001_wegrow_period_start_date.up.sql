ALTER TABLE wegrow_period_schedules
  ADD COLUMN IF NOT EXISTS start_date date;

UPDATE wegrow_period_schedules
SET start_date = (start_month || '-01')::date
WHERE start_date IS NULL;

ALTER TABLE wegrow_period_schedules
  ALTER COLUMN start_date SET NOT NULL;

ALTER TABLE wegrow_period_schedules
  DROP CONSTRAINT IF EXISTS wegrow_period_schedules_start_month_key;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'wegrow_period_schedules_start_date_key'
  ) THEN
    ALTER TABLE wegrow_period_schedules
      ADD CONSTRAINT wegrow_period_schedules_start_date_key UNIQUE (start_date);
  END IF;
END $$;
