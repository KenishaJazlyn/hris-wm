CREATE UNIQUE INDEX IF NOT EXISTS wegrow_activities_name_lower_unique
  ON wegrow_activities (lower(trim(name)));
