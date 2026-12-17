ALTER TABLE attendance_shift_types DROP CONSTRAINT IF EXISTS attendance_shift_types_check;
ALTER TABLE attendance_shift_types ADD CONSTRAINT attendance_shift_types_time_valid CHECK (
  (is_off AND start_time IS NULL AND end_time IS NULL) OR
  (NOT is_off AND start_time IS NOT NULL AND end_time IS NOT NULL AND end_time <> start_time)
);
