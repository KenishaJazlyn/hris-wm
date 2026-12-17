ALTER TABLE attendance_shift_types DROP CONSTRAINT attendance_shift_types_code_check;
ALTER TABLE attendance_shift_types DROP CONSTRAINT attendance_shift_types_end_time_check;
ALTER TABLE attendance_shift_types ALTER COLUMN start_time DROP NOT NULL;
ALTER TABLE attendance_shift_types ALTER COLUMN end_time DROP NOT NULL;
ALTER TABLE attendance_shift_types ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE attendance_shift_types ALTER COLUMN updated_by DROP NOT NULL;
ALTER TABLE attendance_shift_types ADD COLUMN is_off boolean NOT NULL DEFAULT false;
ALTER TABLE attendance_shift_types ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE attendance_shift_types ADD CONSTRAINT attendance_shift_types_code_check CHECK (code ~ '^[A-Z]$');
ALTER TABLE attendance_shift_types ADD CONSTRAINT attendance_shift_types_hours_check CHECK
  ((is_off AND start_time IS NULL AND end_time IS NULL) OR
   (NOT is_off AND start_time IS NOT NULL AND end_time IS NOT NULL AND end_time > start_time));
INSERT INTO attendance_shift_types(id,code,name,start_time,end_time,is_off)
VALUES ('shift-default-m','M','Morning Shift','08:00','17:00',false),
       ('shift-default-a','A','Afternoon Shift','13:00','21:00',false),
       ('shift-default-o','O','Off',NULL,NULL,true);
