package routes

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

const (
	wegrowStatusPending      = "Pending verification"
	wegrowStatusApproved     = "Approved · Points credited"
	wegrowStatusNeedRevision = "Need Revision"
	wegrowStatusRejected     = "Rejected"
)

var wegrowWIB = time.FixedZone("WIB", 7*60*60)

var wegrowMonthsID = [...]string{
	"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

var wegrowMonthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

var wegrowAllowedDurations = map[int]bool{
	1: true, 2: true, 3: true, 4: true, 6: true, 12: true, 24: true,
}

type wegrowPeriodScheduleEntry struct {
	ID             string `json:"id"`
	StartMonth     string `json:"startMonth"`
	StartDate      string `json:"startDate"`
	DurationMonths int    `json:"durationMonths"`
	EffectiveDate  string `json:"effectiveDate"`
	Status         string `json:"status"`
}

type wegrowPeriodInfo struct {
	Key            string                      `json:"key"`
	StartDate      string                      `json:"startDate"`
	EndDate        string                      `json:"endDate"`
	DurationMonths int                         `json:"durationMonths"`
	EffectiveMonth string                      `json:"effectiveMonth"`
	EffectiveDate  string                      `json:"effectiveDate"`
	NextStartDate  string                      `json:"nextStartDate"`
	ProgramStart   string                      `json:"programStart"`
	Started        bool                        `json:"started"`
	CutoffDay      int                         `json:"cutoffDay"`
	CutoffTime     string                      `json:"cutoffTime"`
	CutoffAt       string                      `json:"cutoffAt"`
	Timezone       string                      `json:"timezone"`
	Status         string                      `json:"status"`
	CanSubmit      bool                        `json:"canSubmit"`
	Message        string                      `json:"message"`
	PendingChange  *wegrowPeriodScheduleEntry  `json:"pendingChange,omitempty"`
	Schedule       []wegrowPeriodScheduleEntry `json:"schedule,omitempty"`
	StartAt        time.Time                   `json:"-"`
	EndExclusive   time.Time                   `json:"-"`
}

type wegrowSummaryResponse struct {
	ActiveSeeds         float64          `json:"activeSeeds"`
	TotalSeeds          float64          `json:"totalSeeds"`
	ApprovedSeeds       float64          `json:"approvedSeeds"`
	PendingSubmissions  int              `json:"pendingSubmissions"`
	RevisionSubmissions int              `json:"revisionSubmissions"`
	PendingSeeds        float64          `json:"pendingSeeds"`
	Period              wegrowPeriodInfo `json:"period"`
}

func wegrowNow(a *auth.Service) time.Time {
	if a != nil && a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func formatWegrowDateID(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), wegrowMonthsID[t.Month()], t.Year())
}

func parseMonthIndex(ym string) (int, bool) {
	if !wegrowMonthPattern.MatchString(ym) {
		return 0, false
	}
	y, err1 := strconv.Atoi(ym[:4])
	m, err2 := strconv.Atoi(ym[5:7])
	if err1 != nil || err2 != nil || m < 1 || m > 12 {
		return 0, false
	}
	return y*12 + m - 1, true
}

func parseWegrowDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 10 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s, wegrowWIB)
	if err != nil || t.Format("2006-01-02") != s {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, wegrowWIB), true
}

func addMonthsWIB(t time.Time, months int) time.Time {
	y, m, d := t.Date()
	totalM := int(m) - 1 + months
	ty := y + totalM/12
	tmo := totalM%12 + 1
	if tmo <= 0 {
		ty--
		tmo += 12
	}
	lastDay := time.Date(ty, time.Month(tmo)+1, 0, 0, 0, 0, 0, wegrowWIB).Day()
	if d > lastDay {
		d = lastDay
	}
	return time.Date(ty, time.Month(tmo), d, 0, 0, 0, 0, wegrowWIB)
}

func resolveWegrowPeriod(now time.Time, rawEntries []wegrowPeriodScheduleEntry) wegrowPeriodInfo {
	local := now.In(wegrowWIB)
	todayDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, wegrowWIB)

	entries := make([]wegrowPeriodScheduleEntry, 0, len(rawEntries))
	for _, e := range rawEntries {
		if !wegrowAllowedDurations[e.DurationMonths] {
			continue
		}
		startDate := strings.TrimSpace(e.StartDate)
		if startDate == "" {
			if _, ok := parseMonthIndex(e.StartMonth); ok {
				startDate = e.StartMonth + "-01"
			}
		}
		if _, ok := parseWegrowDate(startDate); !ok {
			continue
		}
		e.StartDate = startDate
		e.StartMonth = startDate[:7]
		e.EffectiveDate = startDate
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		entries = []wegrowPeriodScheduleEntry{{
			ID:             "wg-period-default",
			StartMonth:     "2026-10",
			StartDate:      "2026-10-01",
			DurationMonths: 3,
			EffectiveDate:  "2026-10-01",
		}}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].StartDate < entries[j].StartDate
	})

	first := entries[0]
	selected := first
	for _, e := range entries {
		ed, _ := parseWegrowDate(e.StartDate)
		if !ed.After(todayDate) {
			selected = e
		} else {
			break
		}
	}

	firstStart, _ := parseWegrowDate(first.StartDate)
	selStart, _ := parseWegrowDate(selected.StartDate)
	started := !todayDate.Before(firstStart)

	startAt := selStart
	endExclusive := addMonthsWIB(startAt, selected.DurationMonths)
	if !todayDate.Before(selStart) {
		for i := 0; i < 1200 && !local.Before(endExclusive); i++ {
			startAt = endExclusive
			endExclusive = addMonthsWIB(startAt, selected.DurationMonths)
		}
	}
	cutoffAt := endExclusive.Add(-1 * time.Second)
	cutoffDateStr := cutoffAt.Format("2006-01-02")

	status := "open"
	canSubmit := true
	message := fmt.Sprintf("Periode aktif terbuka hingga %s 23:59:59 WIB.", formatWegrowDateID(cutoffAt))
	if !started || local.Before(startAt) {
		status = "not_started"
		canSubmit = false
		message = fmt.Sprintf("Periode aktif belum dimulai. Pengajuan dibuka mulai %s 00:00:00 WIB.", formatWegrowDateID(startAt))
	} else if !local.Before(endExclusive) {
		status = "ended"
		canSubmit = false
		message = fmt.Sprintf("Periode saat ini telah berakhir (cutoff %s 23:59:59 WIB). Pengajuan berikutnya dibuka mulai %s.", formatWegrowDateID(cutoffAt), formatWegrowDateID(endExclusive))
	}

	var pending *wegrowPeriodScheduleEntry
	history := make([]wegrowPeriodScheduleEntry, len(entries))
	for i := range entries {
		item := entries[i]
		if item.StartDate > cutoffDateStr {
			item.Status = "scheduled"
			if pending == nil {
				cp := item
				pending = &cp
			}
		} else if item.StartDate == selected.StartDate {
			if started {
				item.Status = "active"
			} else {
				item.Status = "not_started"
			}
		} else {
			item.Status = "past"
		}
		history[len(entries)-1-i] = item
	}

	key := startAt.Format("2006-01")
	if selected.DurationMonths > 1 {
		key = startAt.Format("2006-01") + ".." + cutoffAt.Format("2006-01")
	}

	return wegrowPeriodInfo{
		Key:            key,
		StartDate:      startAt.Format("2006-01-02"),
		EndDate:        cutoffAt.Format("2006-01-02"),
		DurationMonths: selected.DurationMonths,
		EffectiveMonth: selected.StartMonth,
		EffectiveDate:  selected.EffectiveDate,
		NextStartDate:  endExclusive.Format("2006-01-02"),
		ProgramStart:   first.EffectiveDate,
		Started:        started,
		CutoffDay:      cutoffAt.Day(),
		CutoffTime:     "23:59:59",
		CutoffAt:       cutoffAt.Format(time.RFC3339),
		Timezone:       "Asia/Jakarta",
		Status:         status,
		CanSubmit:      canSubmit,
		Message:        message,
		PendingChange:  pending,
		Schedule:       history,
		StartAt:        startAt,
		EndExclusive:   endExclusive,
	}
}

func loadWegrowPeriod(ctx context.Context, db *sql.DB, now time.Time) (wegrowPeriodInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, start_month, COALESCE(to_char(start_date, 'YYYY-MM-DD'), start_month || '-01'), duration_months FROM wegrow_period_schedules ORDER BY start_date ASC`)
	if err != nil {
		return wegrowPeriodInfo{}, err
	}
	defer rows.Close()
	entries := []wegrowPeriodScheduleEntry{}
	for rows.Next() {
		var e wegrowPeriodScheduleEntry
		if err = rows.Scan(&e.ID, &e.StartMonth, &e.StartDate, &e.DurationMonths); err != nil {
			return wegrowPeriodInfo{}, err
		}
		entries = append(entries, e)
	}
	if err = rows.Err(); err != nil {
		return wegrowPeriodInfo{}, err
	}
	return resolveWegrowPeriod(now, entries), nil
}

func queryWegrowUserSummary(ctx context.Context, db *sql.DB, ownerID string, now time.Time) (wegrowSummaryResponse, error) {
	period, err := loadWegrowPeriod(ctx, db, now)
	if err != nil {
		return wegrowSummaryResponse{}, err
	}
	res := wegrowSummaryResponse{Period: period}
	err = db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN s.submitted_at >= $2 AND s.submitted_at < $3 THEN c.approved_seeds ELSE 0 END), 0),
		COALESCE(SUM(c.approved_seeds), 0)
	FROM wegrow_seed_credits c
	JOIN wegrow_submissions s ON s.id = c.submission_id
	LEFT JOIN employee_directory ed ON ed.linked_user_id = c.owner_id AND ed.deleted_at IS NULL
	WHERE c.owner_id = $1
		AND s.status = 'Approved · Points credited'
		AND (ed.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed.join_date)`,
		ownerID, period.StartAt, period.EndExclusive).Scan(&res.ActiveSeeds, &res.TotalSeeds)
	if err != nil {
		return wegrowSummaryResponse{}, err
	}
	res.ApprovedSeeds = res.TotalSeeds
	err = db.QueryRowContext(ctx, `SELECT
		COUNT(*) FILTER (WHERE status = 'Pending verification'),
		COUNT(*) FILTER (WHERE status = 'Need Revision'),
		COALESCE(SUM(CASE WHEN status IN ('Pending verification', 'Need Revision') THEN potential_seeds ELSE 0 END), 0)
	FROM wegrow_submissions
	WHERE owner_id = $1`, ownerID).Scan(&res.PendingSubmissions, &res.RevisionSubmissions, &res.PendingSeeds)
	if err != nil {
		return wegrowSummaryResponse{}, err
	}
	return res, nil
}

func wegrowSummary(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") && !a.Can(u, "wegrow.configure") && !a.Can(u, "home.view") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	summary, err := queryWegrowUserSummary(c, a.DB, u.ID, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, summary)
}

func wegrowGetPeriod(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") && !a.Can(u, "wegrow.configure") && !a.Can(u, "home.view") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	period, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, period)
}

func wegrowUpdatePeriod(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		DurationMonths int    `json:"durationMonths"`
		StartDate      string `json:"startDate"`
		StartMonth     string `json:"startMonth"`
	}
	if !bind(c, &p) {
		return
	}
	if !wegrowAllowedDurations[p.DurationMonths] {
		fail(c, 400, "Durasi periode harus 1, 2, 3, 4, 6, 12, atau 24 bulan.")
		return
	}
	p.StartDate = strings.TrimSpace(p.StartDate)
	p.StartMonth = strings.TrimSpace(p.StartMonth)
	if p.StartDate != "" {
		if _, valid := parseWegrowDate(p.StartDate); !valid {
			fail(c, 400, "Format tanggal mulai harus YYYY-MM-DD yang valid.")
			return
		}
	} else if p.StartMonth != "" {
		if _, valid := parseMonthIndex(p.StartMonth); !valid {
			fail(c, 400, "Format bulan mulai harus YYYY-MM.")
			return
		}
		p.StartDate = p.StartMonth + "-01"
	}

	now := wegrowNow(a)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(c, `SELECT id, start_month, COALESCE(to_char(start_date, 'YYYY-MM-DD'), start_month || '-01'), duration_months FROM wegrow_period_schedules ORDER BY start_date ASC FOR UPDATE`)
	if err != nil {
		writeError(c, err)
		return
	}
	entries := []wegrowPeriodScheduleEntry{}
	for rows.Next() {
		var e wegrowPeriodScheduleEntry
		if err = rows.Scan(&e.ID, &e.StartMonth, &e.StartDate, &e.DurationMonths); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		entries = append(entries, e)
	}
	rows.Close()

	current := resolveWegrowPeriod(now, entries)
	if current.Started {
		targetDate := current.NextStartDate
		if p.StartDate != "" {
			if p.StartDate < current.NextStartDate {
				fail(c, 400, fmt.Sprintf("Tanggal mulai tidak boleh overlap dengan periode aktif (minimal %s).", current.NextStartDate))
				return
			}
			targetDate = p.StartDate
		}
		targetMonth := targetDate[:7]
		beforeLabel := fmt.Sprintf("%s (%d bulan)", current.EffectiveDate, current.DurationMonths)
		if current.PendingChange != nil {
			beforeLabel = fmt.Sprintf("%s (%d bulan)", current.PendingChange.EffectiveDate, current.PendingChange.DurationMonths)
		}
		if _, err = tx.ExecContext(c, `DELETE FROM wegrow_period_schedules WHERE start_date >= $1::date`, current.NextStartDate); err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_period_schedules(id, start_month, start_date, duration_months, created_by) VALUES($1, $2, $3::date, $4, $5)`,
			ksuid.New().String(), targetMonth, targetDate, p.DurationMonths, u.ID); err != nil {
			writeError(c, err)
			return
		}
		_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.period_scheduled','wegrow','wegrow_period',$3,$4)`,
			ksuid.New().String(), u.ID, targetDate, fmt.Sprintf("%s menjadwalkan periode WeGrow: before %s -> after %s (%d bulan).", u.Name, beforeLabel, targetDate, p.DurationMonths))
	} else {
		targetDate := current.EffectiveDate
		if p.StartDate != "" {
			targetDate = p.StartDate
		}
		targetMonth := targetDate[:7]
		beforeLabel := fmt.Sprintf("%s (%d bulan)", current.EffectiveDate, current.DurationMonths)
		if _, err = tx.ExecContext(c, `DELETE FROM wegrow_period_schedules`); err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_period_schedules(id, start_month, start_date, duration_months, created_by) VALUES($1, $2, $3::date, $4, $5)`,
			ksuid.New().String(), targetMonth, targetDate, p.DurationMonths, u.ID); err != nil {
			writeError(c, err)
			return
		}
		_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.period_updated','wegrow','wegrow_period',$3,$4)`,
			ksuid.New().String(), u.ID, targetDate, fmt.Sprintf("%s mengatur periode awal WeGrow: before %s -> after %s (%d bulan).", u.Name, beforeLabel, targetDate, p.DurationMonths))
	}

	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	period, err := loadWegrowPeriod(c, a.DB, now)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, period)
}
