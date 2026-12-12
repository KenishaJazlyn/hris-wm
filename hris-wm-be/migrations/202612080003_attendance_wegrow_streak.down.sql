DROP TABLE attendance_wegrow_streaks;
DELETE FROM wegrow_seed_credits WHERE submission_id IN (SELECT id FROM wegrow_submissions WHERE activity_id='wg-clock-in-streak');
DELETE FROM wegrow_events WHERE submission_id IN (SELECT id FROM wegrow_submissions WHERE activity_id='wg-clock-in-streak');
DELETE FROM wegrow_submissions WHERE activity_id='wg-clock-in-streak';
DELETE FROM wegrow_rule_versions WHERE activity_id='wg-clock-in-streak';
DELETE FROM wegrow_activities WHERE id='wg-clock-in-streak';
