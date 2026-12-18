-- One-time adjustment so the active WeGrow period starts on 2026-10-01 (3 months: Oct-Dec 2026).
DELETE FROM wegrow_period_schedules
WHERE id = 'wg-period-initial'
   OR start_date IN (DATE '2026-01-01', DATE '2027-01-01');

INSERT INTO wegrow_period_schedules (id, start_month, start_date, duration_months, created_by)
VALUES (
  'wg-period-initial',
  '2026-10',
  DATE '2026-10-01',
  3,
  (SELECT id FROM users WHERE system_managed = true ORDER BY id LIMIT 1)
)
ON CONFLICT (start_date) DO UPDATE
SET start_month = '2026-10',
    duration_months = 3;
