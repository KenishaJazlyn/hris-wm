CREATE TABLE IF NOT EXISTS wegrow_period_schedules (
  id text PRIMARY KEY,
  start_month text NOT NULL UNIQUE CHECK (start_month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  duration_months integer NOT NULL CHECK (duration_months IN (1, 2, 3, 4, 6, 12, 24)),
  created_by text REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO wegrow_period_schedules(id, start_month, duration_months, created_by)
VALUES (
  'wg-period-initial',
  '2026-10',
  3,
  (SELECT id FROM users WHERE system_managed = true ORDER BY id LIMIT 1)
)
ON CONFLICT (start_month) DO NOTHING;

ALTER TABLE wegrow_activities
  ADD COLUMN IF NOT EXISTS manual_fallback boolean NOT NULL DEFAULT false;

UPDATE wegrow_activities
SET manual_fallback = true
WHERE id = 'wg-daily-drill';

UPDATE wegrow_activities
SET active = false
WHERE id = 'wg-daily-drill'
  AND NOT EXISTS (SELECT 1 FROM wegrow_submissions WHERE activity_id = 'wg-daily-drill');

WITH sys AS (
  SELECT id FROM users WHERE system_managed = true ORDER BY id LIMIT 1
),
catalog(id, name, category, unit, description, evidence_requirements, mode, manual_fallback, seeds_rate) AS (
  VALUES
    ('wg-we-strength', 'We Strength Attendance', 'Do More', 'kedatangan', 'Kehadiran pada sesi We Strength.', 'Bukti kehadiran sesi We Strength.', 'Manual', false, 10::numeric),
    ('wg-grow-hour-training', 'Grow Hour · Training', 'Be More', 'jam training', 'Mengikuti sesi training WM Center yang diselenggarakan atau ditugaskan.', 'Bukti durasi training WM Center yang diselenggarakan atau ditugaskan.', 'Manual', false, 10::numeric),
    ('wg-strava', 'Strava · Every 1 KM', 'Do More', 'km', 'Aktivitas lari/jalan tercatat di Strava minimal 1 km.', 'Minimal 1 km, lampirkan ringkasan Strava.', 'Manual', false, 1.5::numeric),
    ('wg-1000-steps', '1000 Steps A Day', 'Do More', '1.000 langkah', 'Pencapaian langkah harian per 1.000 langkah.', 'Lampirkan tangkapan layar total langkah.', 'Manual', false, 1.5::numeric),
    ('wg-episoden', 'Language Learn · Episoden', 'Be More', 'sesi', 'Latihan percakapan bahasa Inggris melalui Episoden.', 'Bukti keikutsertaan video-call Episoden.', 'Manual', false, 2::numeric),
    ('wg-duolingo', 'Language Learn · Duolingo', 'Be More', '6-day streak', 'Belajar bahasa konsisten 6 hari berturut-turut di Duolingo.', 'Tunjukkan streak 6 hari berturut-turut di Duolingo.', 'Manual', false, 5::numeric),
    ('wg-healthy-lunch', 'Healthy Lunch Check', 'Do More', 'hari', 'Konsumsi makan siang sehat harian.', 'Foto makan siang sehat, satu klaim per hari.', 'Manual', false, 5::numeric),
    ('wg-page-turner', 'Page Turner', 'Be More', 'buku ≥200 halaman', 'Menyelesaikan bacaan buku minimal 200 halaman.', 'Tuliskan judul buku dan bukti penyelesaian minimal 200 halaman.', 'Manual', false, 10::numeric),
    ('wg-quran-2-pages', 'Quran Time · 2 Pages', 'Be More', '2 halaman', 'Membaca Al-Quran per 2 halaman.', 'Bukti pembacaan per dua halaman.', 'Manual', false, 2::numeric),
    ('wg-quran-per-juz', 'Quran Time · Per Juz', 'Be More', 'juz', 'Menyelesaikan bacaan Al-Quran per juz.', 'Bukti penyelesaian per juz.', 'Manual', false, 10::numeric),
    ('wg-daily-drill-fisio', 'Daily Drill · Fisio', 'Be More', 'minggu (min. 5 tugas)', 'Daily Drill Fisio; integrasi otomatis direncanakan, klaim bukti manual tersedia.', 'Lampirkan bukti penyelesaian minimal 5 tugas Daily Drill Fisio dalam seminggu.', 'Automatic', true, 5::numeric),
    ('wg-daily-drill-fo', 'Daily Drill · Front Office', 'Be More', 'minggu (min. 5 tugas)', 'Daily Drill Front Office; integrasi otomatis direncanakan, klaim bukti manual tersedia.', 'Lampirkan bukti penyelesaian minimal 5 tugas Daily Drill Front Office dalam seminggu.', 'Automatic', true, 5::numeric)
),
ins_act AS (
  INSERT INTO wegrow_activities(id, name, category, unit, description, evidence_requirements, mode, manual_fallback, created_by)
  SELECT c.id, c.name, c.category, c.unit, c.description, c.evidence_requirements, c.mode, c.manual_fallback, sys.id
  FROM catalog c
  CROSS JOIN sys
  ON CONFLICT (id) DO NOTHING
  RETURNING id
)
INSERT INTO wegrow_rule_versions(id, activity_id, version, seeds_rate, created_by)
SELECT c.id || '-v1', c.id, 1, c.seeds_rate, sys.id
FROM catalog c
CROSS JOIN sys
WHERE EXISTS (SELECT 1 FROM wegrow_activities a WHERE a.id = c.id)
ON CONFLICT (activity_id, version) DO NOTHING;
