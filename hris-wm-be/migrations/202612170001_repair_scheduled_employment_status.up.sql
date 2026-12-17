ALTER TABLE employee_directory
  ADD COLUMN IF NOT EXISTS scheduled_employment_status text
  CHECK (scheduled_employment_status IN ('Inactive', 'Resigned'));
