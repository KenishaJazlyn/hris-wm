INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by)
SELECT 'wg-clock-in-streak','Clock In Streak','Do More','6-day streak',
 'Automatic credit after six consecutive scheduled workdays with valid Clock In; OFF days preserve the streak.',
 'Published shift and attendance Clock In required.','Automatic',u.id
FROM users u WHERE u.system_managed=true ORDER BY u.id LIMIT 1
ON CONFLICT(id) DO NOTHING;
INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by)
SELECT 'wg-clock-in-streak-v1','wg-clock-in-streak',1,10,u.id
FROM users u WHERE u.system_managed=true AND EXISTS(SELECT 1 FROM wegrow_activities WHERE id='wg-clock-in-streak') ORDER BY u.id LIMIT 1
ON CONFLICT(id) DO NOTHING;
CREATE TABLE attendance_wegrow_streaks (
 id text PRIMARY KEY,
 owner_id text NOT NULL REFERENCES users(id),
 first_work_date date NOT NULL,
 last_work_date date NOT NULL,
 submission_id text NOT NULL UNIQUE REFERENCES wegrow_submissions(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(owner_id,last_work_date),
 CHECK(first_work_date <= last_work_date)
);
CREATE INDEX attendance_wegrow_streaks_owner_idx ON attendance_wegrow_streaks(owner_id,first_work_date,last_work_date);
