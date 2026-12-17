DELETE FROM wegrow_rule_versions
WHERE activity_id IN (
  'wg-we-strength', 'wg-grow-hour-training', 'wg-strava', 'wg-1000-steps',
  'wg-episoden', 'wg-duolingo', 'wg-healthy-lunch', 'wg-page-turner',
  'wg-quran-2-pages', 'wg-quran-per-juz', 'wg-daily-drill-fisio', 'wg-daily-drill-fo'
)
AND NOT EXISTS (
  SELECT 1 FROM wegrow_submissions s WHERE s.activity_id = wegrow_rule_versions.activity_id
);

DELETE FROM wegrow_activities
WHERE id IN (
  'wg-we-strength', 'wg-grow-hour-training', 'wg-strava', 'wg-1000-steps',
  'wg-episoden', 'wg-duolingo', 'wg-healthy-lunch', 'wg-page-turner',
  'wg-quran-2-pages', 'wg-quran-per-juz', 'wg-daily-drill-fisio', 'wg-daily-drill-fo'
)
AND NOT EXISTS (
  SELECT 1 FROM wegrow_submissions s WHERE s.activity_id = wegrow_activities.id
);

UPDATE wegrow_activities SET active = true WHERE id = 'wg-daily-drill';

ALTER TABLE wegrow_activities DROP COLUMN IF EXISTS manual_fallback;

DROP TABLE IF EXISTS wegrow_period_schedules;
