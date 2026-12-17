package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
)

var wib = time.FixedZone("WIB", 7*60*60)

type demoGrower struct {
	id, code, name, email, dept, pos string
}

type seedEntry struct {
	suffix     string
	ownerID    string
	activityID string
	qty        float64
	status     string
	submitted  time.Time
	details    string
	note       string
}

func main() {
	reset := flag.Bool("reset", false, "Delete existing wg-demo-* WeGrow seed records before inserting fresh data")
	flag.Parse()

	if err := localenv.Load(); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("APP_ENV") != "development" {
		log.Fatal("WeGrow demo seed is allowed only when APP_ENV=development")
	}
	dsn, err := dbconfig.DSN()
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("database configuration invalid")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		log.Fatalf("database unavailable: %v", err)
	}
	var dbName string
	if err = db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		log.Fatal(err)
	}
	if !strings.HasSuffix(strings.ToLower(dbName), "_dev") && !strings.HasSuffix(strings.ToLower(dbName), "_test") {
		log.Fatalf("refusing to seed database %q without _dev or _test suffix", dbName)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()

	if *reset {
		if _, err = tx.ExecContext(ctx, `DELETE FROM wegrow_seed_credits WHERE submission_id LIKE 'wg-demo-%'`); err != nil {
			log.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM wegrow_events WHERE submission_id LIKE 'wg-demo-%'`); err != nil {
			log.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM wegrow_submissions WHERE id LIKE 'wg-demo-%'`); err != nil {
			log.Fatal(err)
		}
		log.Println("Cleared existing wg-demo-* WeGrow submissions.")
	}

	// Find a reviewer / system actor ID for credited_by & activity created_by.
	var actorID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE system_managed = true ORDER BY id LIMIT 1`).Scan(&actorID)
	if err != nil {
		err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE status = 'Active' ORDER BY created_at ASC LIMIT 1`).Scan(&actorID)
	}
	if err != nil {
		log.Fatal("no user found in database; run bootstrap/seed-dev first")
	}

	// Ensure a branch exists for demo growers.
	var branchID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM branches WHERE status = 'Active' ORDER BY name ASC LIMIT 1`).Scan(&branchID)
	if err == sql.ErrNoRows {
		branchID = "wg-demo-branch"
		if _, err = tx.ExecContext(ctx, `INSERT INTO branches(id,code,name,status,schedule_type) VALUES($1,'HQ','Head Office','Active','fixed') ON CONFLICT(id) DO NOTHING`, branchID); err != nil {
			log.Fatal(err)
		}
	} else if err != nil {
		log.Fatal(err)
	}

	// Ensure active WeGrow period schedule covers today with 3-month cycles.
	now := time.Now().In(wib)
	activeStart, activeEnd, err := ensureActivePeriod(ctx, tx, actorID, now)
	if err != nil {
		log.Fatalf("ensureActivePeriod failed: %v", err)
	}

	// Ensure key activities & rule versions exist (works even if migration ran before bootstrap).
	if err = ensureCatalog(ctx, tx, actorID); err != nil {
		log.Fatalf("ensureCatalog failed: %v", err)
	}

	// Ensure 12 active demo growers linked to employee_directory (join_date = 2024-01-01).
	growers := []demoGrower{
		{"wg-demo-grower-01", "WG-DEMO-01", "Rina Putri", "rina.wegrow@demo.test", "Physiotherapy", "Senior Physiotherapist"},
		{"wg-demo-grower-02", "WG-DEMO-02", "Andi Saputra", "andi.wegrow@demo.test", "Operations", "Front Office Lead"},
		{"wg-demo-grower-03", "WG-DEMO-03", "Budi Santoso", "budi.wegrow@demo.test", "Physiotherapy", "Physiotherapist"},
		{"wg-demo-grower-04", "WG-DEMO-04", "Citra Lestari", "citra.wegrow@demo.test", "People & Culture", "HR Specialist"},
		{"wg-demo-grower-05", "WG-DEMO-05", "Dimas Pratama", "dimas.wegrow@demo.test", "Marketing", "Brand Executive"},
		{"wg-demo-grower-06", "WG-DEMO-06", "Eka Wijaya", "eka.wegrow@demo.test", "Finance", "Finance Analyst"},
		{"wg-demo-grower-07", "WG-DEMO-07", "Fajar Nugroho", "fajar.wegrow@demo.test", "Operations", "Clinic Coordinator"},
		{"wg-demo-grower-08", "WG-DEMO-08", "Gita Maharani", "gita.wegrow@demo.test", "Physiotherapy", "Physiotherapist"},
		{"wg-demo-grower-09", "WG-DEMO-09", "Hendra Kusuma", "hendra.wegrow@demo.test", "IT & Product", "Product Engineer"},
		{"wg-demo-grower-10", "WG-DEMO-10", "Intan Permata", "intan.wegrow@demo.test", "Customer Care", "Patient Advisor"},
		{"wg-demo-grower-11", "WG-DEMO-11", "Joko Susilo", "joko.wegrow@demo.test", "General Affairs", "Facility Staff"},
		{"wg-demo-grower-12", "WG-DEMO-12", "Kartika Dewi", "kartika.wegrow@demo.test", "Operations", "Front Office Staff"},
	}

	pwHash, err := bcrypt.GenerateFromPassword([]byte("WeGrowDemo#2026!"), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	for _, g := range growers {
		if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,name,email,department,branch_id,status,system_managed)
			VALUES($1,$2,$3,$4,$5,'Active',false) ON CONFLICT(id) DO NOTHING`,
			g.id, g.name, g.email, g.dept, branchID); err != nil {
			log.Fatalf("insert demo user %s: %v", g.id, err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_auth(user_id,password_hash,must_change_password)
			VALUES($1,$2,false) ON CONFLICT(user_id) DO NOTHING`, g.id, string(pwHash)); err != nil {
			log.Fatalf("insert demo auth %s: %v", g.id, err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role_id)
			SELECT $1,id FROM roles WHERE role_key='employee' ON CONFLICT DO NOTHING`, g.id); err != nil {
			log.Fatalf("insert demo role %s: %v", g.id, err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO employee_directory(id,linked_user_id,employee_code,full_name,email,department,branch_id,position,employment_type,employment_status,join_date)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'Permanent','Active','2024-01-01')
			ON CONFLICT(linked_user_id) DO NOTHING`,
			"emp-"+g.id, g.id, g.code, g.name, g.email, g.dept, branchID, g.pos); err != nil {
			log.Fatalf("insert demo directory %s: %v", g.id, err)
		}
	}

	// Build distinct period timestamps relative to `now` (WIB) so every leaderboard tab differs!
	curMonthStart := time.Date(now.Year(), now.Month(), 1, 9, 0, 0, 0, wib)
	tCurrentMonth := now.AddDate(0, 0, -1)
	if tCurrentMonth.Before(curMonthStart) {
		tCurrentMonth = curMonthStart.Add(2 * time.Hour)
	}

	// Earlier in Active Period (strictly before current month, inside active period if multi-month)
	tActivePrevMonth := activeStart.AddDate(0, 0, 5)
	if !tActivePrevMonth.Before(curMonthStart) {
		// Active period started this month; fall back to previous month for quarterly/half/annual contrast
		tActivePrevMonth = curMonthStart.AddDate(0, -1, 10)
	}

	// Earlier in current Quarter (different from current month if month is 2nd/3rd of quarter)
	qMonth := ((now.Month()-1)/3)*3 + 1
	qStart := time.Date(now.Year(), qMonth, 1, 10, 0, 0, 0, wib)
	tQuarterEarly := qStart.AddDate(0, 0, 8)
	if !tQuarterEarly.Before(curMonthStart) {
		tQuarterEarly = curMonthStart.AddDate(0, -1, 12)
	}

	// Earlier in current Half-Year (outside current quarter when in Q2 or Q4)
	hMonth := time.Month(1)
	if now.Month() > 6 {
		hMonth = 7
	}
	hStart := time.Date(now.Year(), hMonth, 1, 10, 0, 0, 0, wib)
	tHalfEarly := hStart.AddDate(0, 0, 12)
	if !tHalfEarly.Before(qStart) {
		tHalfEarly = qStart.AddDate(0, -2, 10)
	}

	// Earlier in current Year (H1 when currently in H2, or Jan 10 otherwise)
	yStart := time.Date(now.Year(), 1, 1, 10, 0, 0, 0, wib)
	tYearEarly := yStart.AddDate(0, 1, 14) // Feb 15 of current year
	if !tYearEarly.Before(hStart) {
		tYearEarly = hStart.AddDate(0, -4, 10)
	}

	// Previous Year (only in All Time!)
	tLastYear := time.Date(now.Year()-1, 8, 15, 10, 0, 0, 0, wib)

	entries := []seedEntry{
		// === 1. CURRENT MONTH (Monthly leader: Rina Putri = 39 Seeds) ===
		{"m-01", "wg-demo-grower-01", "wg-we-strength", 2, "Approved · Points credited", tCurrentMonth, "Hadir 2 sesi We Strength bulan ini.", "Terverifikasi HR"},
		{"m-02", "wg-demo-grower-01", "wg-strava", 6, "Approved · Points credited", tCurrentMonth.Add(1 * time.Hour), "Lari pagi 6 km tercatat di Strava.", "Terverifikasi HR"},
		{"m-03", "wg-demo-grower-01", "wg-grow-hour-training", 1, "Approved · Points credited", tCurrentMonth.Add(2 * time.Hour), "Training klinis internal 1 jam.", "Terverifikasi HR"},

		{"m-04", "wg-demo-grower-02", "wg-we-strength", 2, "Approved · Points credited", tCurrentMonth, "Hadir 2 sesi We Strength.", "Terverifikasi HR"},
		{"m-05", "wg-demo-grower-02", "wg-healthy-lunch", 2, "Approved · Points credited", tCurrentMonth.Add(1 * time.Hour), "Healthy lunch 2 hari.", "Terverifikasi HR"},

		{"m-06", "wg-demo-grower-03", "wg-page-turner", 2, "Approved · Points credited", tCurrentMonth, "Selesai membaca 2 buku >200 halaman.", "Terverifikasi HR"},
		{"m-07", "wg-demo-grower-03", "wg-1000-steps", 4, "Approved · Points credited", tCurrentMonth.Add(1 * time.Hour), "4.000 langkah harian.", "Terverifikasi HR"},

		{"m-08", "wg-demo-grower-04", "wg-quran-per-juz", 2, "Approved · Points credited", tCurrentMonth, "Menyelesaikan 2 juz Al-Quran.", "Terverifikasi HR"},
		{"m-09", "wg-demo-grower-05", "wg-duolingo", 3, "Approved · Points credited", tCurrentMonth, "3x streak 6 hari Duolingo.", "Terverifikasi HR"},
		{"m-10", "wg-demo-grower-06", "wg-weight-management", 1, "Approved · Points credited", tCurrentMonth, "Progress mingguan turun 0.6 kg.", "Terverifikasi HR"},
		{"m-11", "wg-demo-grower-07", "wg-episoden", 4, "Approved · Points credited", tCurrentMonth, "4 sesi video call Episoden.", "Terverifikasi HR"},
		{"m-12", "wg-demo-grower-08", "wg-healthy-lunch", 1, "Approved · Points credited", tCurrentMonth, "Foto makan siang sehat.", "Terverifikasi HR"},
		{"m-13", "wg-demo-grower-09", "wg-strava", 3, "Approved · Points credited", tCurrentMonth, "Jogging 3 km di Strava (4.5 Seeds).", "Terverifikasi HR"},
		{"m-14", "wg-demo-grower-10", "wg-quran-2-pages", 1, "Approved · Points credited", tCurrentMonth, "Membaca 2 halaman Al-Quran.", "Terverifikasi HR"},
		// Growers 11 & 12 intentionally have 0 approved Seeds so View All Rankings shows 0-seed employees!

		// === 2. EARLIER IN ACTIVE PERIOD / QUARTER (Active Period & Quarterly leader: Andi Saputra) ===
		{"ap-01", "wg-demo-grower-02", "wg-grow-hour-training", 5, "Approved · Points credited", tActivePrevMonth, "Training operasional 5 jam pada awal periode aktif.", "Terverifikasi HR"},
		{"ap-02", "wg-demo-grower-06", "wg-we-strength", 3, "Approved · Points credited", tActivePrevMonth.Add(3 * time.Hour), "3 kedatangan We Strength awal periode.", "Terverifikasi HR"},
		{"ap-03", "wg-demo-grower-07", "wg-daily-drill-fo", 4, "Approved · Points credited", tQuarterEarly, "4 minggu Daily Drill Front Office (manual fallback).", "Terverifikasi HR"},

		// === 3. EARLIER IN HALF-YEAR (Half-yearly leader: Budi Santoso) ===
		{"hy-01", "wg-demo-grower-03", "wg-grow-hour-training", 9, "Approved · Points credited", tHalfEarly, "Program pelatihan fisioterapi 9 jam semester berjalan.", "Terverifikasi HR"},
		{"hy-02", "wg-demo-grower-08", "wg-we-strength", 5, "Approved · Points credited", tHalfEarly.Add(2 * time.Hour), "5 sesi We Strength semester berjalan.", "Terverifikasi HR"},

		// === 4. EARLIER IN CURRENT YEAR (Annually leader: Citra Lestari) ===
		{"yr-01", "wg-demo-grower-04", "wg-grow-hour-training", 14, "Approved · Points credited", tYearEarly, "Sertifikasi & training HR 14 jam awal tahun.", "Terverifikasi HR"},
		{"yr-02", "wg-demo-grower-09", "wg-page-turner", 6, "Approved · Points credited", tYearEarly.Add(2 * time.Hour), "6 buku pengembangan diri awal tahun.", "Terverifikasi HR"},

		// === 5. PREVIOUS YEAR (All Time leader: Dimas Pratama) ===
		{"all-01", "wg-demo-grower-05", "wg-grow-hour-training", 22, "Approved · Points credited", tLastYear, "Kontribusi training & workshop tahun lalu.", "Terverifikasi HR"},
		{"all-02", "wg-demo-grower-01", "wg-page-turner", 4, "Approved · Points credited", tLastYear.Add(2 * time.Hour), "4 buku dibaca tahun lalu.", "Terverifikasi HR"},

		// === 6. PENDING, NEED REVISION, REJECTED (for HR Verification Inbox testing) ===
		{"pend-01", "wg-demo-grower-01", "wg-daily-drill-fisio", 2, "Pending verification", now.Add(-3 * time.Hour), "Bukti penyelesaian Daily Drill Fisio 2 minggu (manual fallback).", ""},
		{"pend-02", "wg-demo-grower-02", "wg-strava", 5, "Pending verification", now.Add(-2 * time.Hour), "Lari sore 5 km, screenshot Strava terlampir.", ""},
		{"pend-03", "wg-demo-grower-03", "wg-healthy-lunch", 2, "Pending verification", now.Add(-1 * time.Hour), "Makan siang sehat 2 hari berturut-turut.", ""},
		{"rev-01", "wg-demo-grower-04", "wg-1000-steps", 5, "Need Revision", now.Add(-24 * time.Hour), "Tangkapan layar langkah harian 5.000 langkah.", "Tanggal pada screenshot tidak terlihat jelas, mohon unggah ulang."},
		{"rej-01", "wg-demo-grower-05", "wg-healthy-lunch", 3, "Rejected", now.Add(-48 * time.Hour), "Foto menu makan siang.", "Bukti duplikat dengan pengajuan sebelumnya."},
	}

	// Also seed personal history for up to 15 recently active non-demo, non-system users so whoever logs in sees rich data!
	existingRows, err := tx.QueryContext(ctx, `SELECT u.id, ed.join_date
		FROM users u
		LEFT JOIN employee_directory ed ON ed.linked_user_id = u.id AND ed.deleted_at IS NULL
		WHERE u.status = 'Active' AND u.system_managed = false AND u.id NOT LIKE 'wg-demo-%'
		ORDER BY u.updated_at DESC
		LIMIT 15`)
	if err != nil {
		log.Fatal(err)
	}
	type existingUser struct {
		id       string
		joinDate sql.NullTime
	}
	existing := []existingUser{}
	for existingRows.Next() {
		var eu existingUser
		if err = existingRows.Scan(&eu.id, &eu.joinDate); err != nil {
			existingRows.Close()
			log.Fatal(err)
		}
		existing = append(existing, eu)
	}
	existingRows.Close()

	for idx, eu := range existing {
		tag := fmt.Sprintf("u%02d", idx+1)
		entries = append(entries,
			seedEntry{tag + "-cur-app-1", eu.id, "wg-we-strength", 1, "Approved · Points credited", tCurrentMonth, "Kehadiran sesi We Strength bulan ini.", "Terverifikasi HR"},
			seedEntry{tag + "-cur-app-2", eu.id, "wg-strava", 4, "Approved · Points credited", tCurrentMonth.Add(30 * time.Minute), "Lari 4 km di Strava (6 Seeds).", "Terverifikasi HR"},
			seedEntry{tag + "-cur-pend", eu.id, "wg-daily-drill-fisio", 1, "Pending verification", now.Add(-90 * time.Minute), "Penyelesaian 5 tugas Daily Drill minggu ini (manual fallback).", ""},
			seedEntry{tag + "-cur-rev", eu.id, "wg-healthy-lunch", 1, "Need Revision", now.Add(-20 * time.Hour), "Foto makan siang sehat.", "Mohon sertakan timestamp pada foto bukti."},
			seedEntry{tag + "-cur-rej", eu.id, "wg-page-turner", 1, "Rejected", now.Add(-36 * time.Hour), "Ringkasan buku 120 halaman.", "Minimal jumlah halaman buku adalah 200 halaman."},
		)
		// Add historical approved credit from last year only if compatible with join_date so Total Seeds > Active Seeds!
		if !eu.joinDate.Valid || !tLastYear.Before(eu.joinDate.Time) {
			entries = append(entries, seedEntry{tag + "-prev-yr", eu.id, "wg-grow-hour-training", 3, "Approved · Points credited", tLastYear, "Training tahun lalu (masuk Total Seeds, tidak masuk Active Seeds).", "Terverifikasi HR"})
		}
	}

	// Cache latest rule version + rate per activity in a single query to minimize remote DB roundtrips.
	type ruleInfo struct {
		id   string
		rate float64
	}
	ruleCache := map[string]ruleInfo{}
	rRows, err := tx.QueryContext(ctx, `SELECT DISTINCT ON (activity_id) activity_id, id, seeds_rate
		FROM wegrow_rule_versions ORDER BY activity_id, version DESC`)
	if err != nil {
		log.Fatalf("load rule versions: %v", err)
	}
	for rRows.Next() {
		var actID, ruleID string
		var rate float64
		if err = rRows.Scan(&actID, &ruleID, &rate); err != nil {
			rRows.Close()
			log.Fatal(err)
		}
		ruleCache[actID] = ruleInfo{id: ruleID, rate: rate}
	}
	rRows.Close()

	inserted := 0
	for _, e := range entries {
		ri, okRule := ruleCache[e.activityID]
		if !okRule {
			log.Fatalf("missing rule version for activity %s", e.activityID)
		}
		ok, err := insertSeedSubmission(ctx, tx, e, actorID, ri.id, ri.rate)
		if err != nil {
			log.Fatalf("insert submission %s: %v", e.suffix, err)
		}
		if ok {
			inserted++
		}
	}

	if err = tx.Commit(); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("WeGrow demo data seeded in %s (%d new submissions ensured).\n", dbName, inserted)
	fmt.Printf("Active Period: %s s/d %s (23:59:59 WIB)\n", activeStart.Format("2006-01-02"), activeEnd.Format("2006-01-02"))
	fmt.Println("Expected #1 Grower per Top Growers tab (untuk 12 demo growers):")
	fmt.Println("  - Monthly      : Rina Putri")
	fmt.Println("  - Active Period: Andi Saputra (jika periode aktif > 1 bulan & mulai sebelum bulan ini)")
	fmt.Println("  - Half-yearly  : Budi Santoso")
	fmt.Println("  - Annually     : Citra Lestari")
	fmt.Println("  - All time     : Dimas Pratama")
	fmt.Println("  - 0 Seeds      : Joko Susilo & Kartika Dewi (terlihat di View All Rankings)")
	fmt.Println("Tip: jalankan dengan flag -reset jika ingin reset & re-seed data wg-demo-*.")
}

func ensureActivePeriod(ctx context.Context, tx *sql.Tx, actorID string, now time.Time) (time.Time, time.Time, error) {
	// Ensure wegrow_period_schedules has at least one row covering now (default 3-month cycle aligned to current quarter).
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM wegrow_period_schedules`).Scan(&count); err != nil {
		return time.Time{}, time.Time{}, err
	}
	if count == 0 {
		qMonth := ((now.Month()-1)/3)*3 + 1
		startYM := fmt.Sprintf("%04d-%02d", now.Year(), qMonth)
		if _, err := tx.ExecContext(ctx, `INSERT INTO wegrow_period_schedules(id,start_month,duration_months,created_by) VALUES('wg-period-initial',$1,3,$2) ON CONFLICT DO NOTHING`, startYM, actorID); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT start_month, duration_months FROM wegrow_period_schedules ORDER BY start_month ASC`)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	defer rows.Close()
	type sched struct {
		ym  string
		dur int
	}
	list := []sched{}
	for rows.Next() {
		var s sched
		if err = rows.Scan(&s.ym, &s.dur); err != nil {
			return time.Time{}, time.Time{}, err
		}
		list = append(list, s)
	}
	dateIdx := now.Year()*12 + int(now.Month()) - 1
	sel := list[0]
	for _, s := range list {
		y, _ := strconv.Atoi(s.ym[:4])
		m, _ := strconv.Atoi(s.ym[5:7])
		if y*12+m-1 <= dateIdx {
			sel = s
		}
	}
	y, _ := strconv.Atoi(sel.ym[:4])
	m, _ := strconv.Atoi(sel.ym[5:7])
	anchor := y*12 + m - 1
	cycleIdx := anchor
	if dateIdx >= anchor {
		cycleIdx = anchor + ((dateIdx-anchor)/sel.dur)*sel.dur
	}
	startAt := time.Date(cycleIdx/12, time.Month(cycleIdx%12+1), 1, 0, 0, 0, 0, wib)
	endExclusive := time.Date((cycleIdx+sel.dur)/12, time.Month((cycleIdx+sel.dur)%12+1), 1, 0, 0, 0, 0, wib)
	return startAt, endExclusive.Add(-time.Second), nil
}

func ensureCatalog(ctx context.Context, tx *sql.Tx, actorID string) error {
	catalog := []struct {
		id, name, cat, unit, desc, req, mode string
		fallback                             bool
		rate                                 float64
	}{
		{"wg-we-strength", "We Strength Attendance", "Do More", "kedatangan", "Kehadiran pada sesi We Strength.", "Bukti kehadiran sesi We Strength.", "Manual", false, 10},
		{"wg-grow-hour-training", "Grow Hour · Training", "Be More", "jam training", "Mengikuti sesi training WM Center.", "Bukti durasi training WM Center.", "Manual", false, 10},
		{"wg-strava", "Strava · Every 1 KM", "Do More", "km", "Aktivitas lari/jalan di Strava minimal 1 km.", "Minimal 1 km, lampirkan ringkasan Strava.", "Manual", false, 1.5},
		{"wg-1000-steps", "1000 Steps A Day", "Do More", "1.000 langkah", "Pencapaian langkah harian per 1.000 langkah.", "Lampirkan tangkapan layar total langkah.", "Manual", false, 1.5},
		{"wg-episoden", "Language Learn · Episoden", "Be More", "sesi", "Latihan bahasa Inggris melalui Episoden.", "Bukti keikutsertaan video-call Episoden.", "Manual", false, 2},
		{"wg-duolingo", "Language Learn · Duolingo", "Be More", "6-day streak", "Belajar bahasa 6 hari berturut-turut di Duolingo.", "Tunjukkan streak 6 hari berturut-turut.", "Manual", false, 5},
		{"wg-weight-management", "Weight Management", "Do More", "minggu valid", "Progress mingguan min. 0,5 kg.", "Lampirkan bukti penimbangan mingguan.", "Manual", false, 10},
		{"wg-healthy-lunch", "Healthy Lunch Check", "Do More", "hari", "Konsumsi makan siang sehat harian.", "Foto makan siang sehat, satu klaim per hari.", "Manual", false, 5},
		{"wg-clock-in-streak", "Clock In Streak", "Do More", "6-day streak", "Automatic credit after six consecutive scheduled workdays with valid Clock In.", "Published shift and attendance Clock In required.", "Automatic", false, 10},
		{"wg-page-turner", "Page Turner", "Be More", "buku ≥200 halaman", "Menyelesaikan bacaan buku minimal 200 halaman.", "Tuliskan judul buku dan bukti selesai ≥200 halaman.", "Manual", false, 10},
		{"wg-quran-2-pages", "Quran Time · 2 Pages", "Be More", "2 halaman", "Membaca Al-Quran per 2 halaman.", "Bukti pembacaan per dua halaman.", "Manual", false, 2},
		{"wg-quran-per-juz", "Quran Time · Per Juz", "Be More", "juz", "Menyelesaikan bacaan Al-Quran per juz.", "Bukti penyelesaian per juz.", "Manual", false, 10},
		{"wg-daily-drill-fisio", "Daily Drill · Fisio", "Be More", "minggu (min. 5 tugas)", "Daily Drill Fisio (manual fallback tersedia).", "Lampirkan bukti penyelesaian min. 5 tugas dalam seminggu.", "Automatic", true, 5},
		{"wg-daily-drill-fo", "Daily Drill · Front Office", "Be More", "minggu (min. 5 tugas)", "Daily Drill Front Office (manual fallback tersedia).", "Lampirkan bukti penyelesaian min. 5 tugas dalam seminggu.", "Automatic", true, 5},
	}
	for _, a := range catalog {
		if _, err := tx.ExecContext(ctx, `INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(id) DO NOTHING`,
			a.id, a.name, a.cat, a.unit, a.desc, a.req, a.mode, a.fallback, actorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by)
			VALUES($1,$2,1,$3,$4) ON CONFLICT(activity_id,version) DO NOTHING`,
			a.id+"-v1", a.id, a.rate, actorID); err != nil {
			return err
		}
	}
	return nil
}

func insertSeedSubmission(ctx context.Context, tx *sql.Tx, e seedEntry, actorID, ruleID string, rate float64) (bool, error) {
	sid := "wg-demo-" + e.suffix
	potential := math.Round(e.qty*rate*100) / 100
	periodKey := e.submitted.In(wib).Format("2006-01")
	evidence := fmt.Sprintf(`[{"name":"evidence-%s.jpg","size":245760,"type":"image/jpeg"}]`, e.suffix)

	res, err := tx.ExecContext(ctx, `INSERT INTO wegrow_submissions
		(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,evidence,activity_details,note,idempotency_key,submitted_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12,$13,$14,$14)
		ON CONFLICT(id) DO NOTHING`,
		sid, e.activityID, ruleID, e.ownerID, e.qty, rate, potential, periodKey, e.status, evidence, e.details, e.note, sid, e.submitted)
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return false, nil
	}

	if _, err = tx.ExecContext(ctx, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,to_status,note,created_at)
		VALUES($1,$2,$3,'submitted','Pending verification','',$4) ON CONFLICT(id) DO NOTHING`,
		sid+"-ev-sub", sid, e.ownerID, e.submitted); err != nil {
		return false, err
	}

	if e.status != "Pending verification" {
		action := map[string]string{
			"Approved · Points credited": "approved",
			"Rejected":                   "rejected",
			"Need Revision":              "need_revision",
		}[e.status]
		if _, err = tx.ExecContext(ctx, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,from_status,to_status,note,created_at)
			VALUES($1,$2,$3,$4,'Pending verification',$5,$6,$7) ON CONFLICT(id) DO NOTHING`,
			sid+"-ev-dec", sid, actorID, action, e.status, e.note, e.submitted.Add(15*time.Minute)); err != nil {
			return false, err
		}
	}

	if e.status == "Approved · Points credited" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_at,credited_by)
			VALUES($1,$2,$3,$3,$4,$5) ON CONFLICT(submission_id) DO NOTHING`,
			sid, e.ownerID, potential, e.submitted.Add(15*time.Minute), actorID); err != nil {
			return false, err
		}
	}
	return true, nil
}
