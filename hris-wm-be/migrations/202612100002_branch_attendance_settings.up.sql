ALTER TABLE branches
  ADD COLUMN description text NOT NULL DEFAULT '',
  ADD COLUMN schedule_type text NOT NULL DEFAULT 'monthly' CHECK (schedule_type IN ('monthly','fixed')),
  ADD COLUMN fixed_start time,
  ADD COLUMN fixed_end time,
  ADD COLUMN fixed_days integer[] NOT NULL DEFAULT ARRAY[1,2,3,4,5],
  ADD COLUMN fixed_effective_date date NOT NULL DEFAULT CURRENT_DATE;
ALTER TABLE branches ADD CONSTRAINT branches_fixed_schedule_valid CHECK (
  schedule_type <> 'fixed' OR (fixed_start IS NOT NULL AND fixed_end IS NOT NULL AND cardinality(fixed_days) BETWEEN 1 AND 7)
);
CREATE UNIQUE INDEX branches_name_unique_ci ON branches (lower(btrim(name)));
ALTER TABLE attendance_shifts ADD COLUMN source text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','fixed'));
