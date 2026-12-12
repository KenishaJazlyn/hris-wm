CREATE TABLE attendance_shift_periods (
 id text PRIMARY KEY,
 branch_id text NOT NULL REFERENCES branches(id),
 month_start date NOT NULL CHECK(EXTRACT(DAY FROM month_start)=1),
 status text NOT NULL DEFAULT 'Draft' CHECK(status IN ('Draft','Published')),
 version integer NOT NULL DEFAULT 1,
 created_by text NOT NULL REFERENCES users(id),
 published_by text REFERENCES users(id),
 published_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(branch_id,month_start)
);
INSERT INTO attendance_shift_periods(id,branch_id,month_start,status,created_by)
SELECT md5(s.branch_id||date_trunc('month',s.work_date)::date::text),s.branch_id,date_trunc('month',s.work_date)::date,'Draft',min(s.updated_by)
FROM attendance_shifts s GROUP BY s.branch_id,date_trunc('month',s.work_date)::date;
