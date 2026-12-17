ALTER TABLE attendance_shift_periods ADD COLUMN published_version integer NOT NULL DEFAULT 0;
UPDATE attendance_shift_periods SET published_version=version WHERE status='Published';
CREATE TABLE attendance_published_shifts AS SELECT * FROM attendance_shifts WITH NO DATA;
ALTER TABLE attendance_published_shifts ADD PRIMARY KEY (employee_id,work_date);
CREATE INDEX attendance_published_shifts_branch_date_idx ON attendance_published_shifts(branch_id,work_date);
INSERT INTO attendance_published_shifts SELECT s.* FROM attendance_shifts s
JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date
WHERE p.status='Published' AND s.source<>'fixed';
CREATE VIEW attendance_effective_shifts AS
 SELECT * FROM attendance_published_shifts
 UNION ALL SELECT * FROM attendance_shifts WHERE source='fixed';
