package routes

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type wegrowPeriodWindow struct {
	Period       string
	Start        time.Time
	EndExclusive time.Time
	StartDate    string
	EndDate      string
	Label        string
}

type wegrowReportRow struct {
	UserID               string  `json:"userId"`
	EmployeeCode         string  `json:"employeeCode"`
	Name                 string  `json:"name"`
	Department           string  `json:"department"`
	BranchName           string  `json:"branchName"`
	EmploymentStatus     string  `json:"employmentStatus"`
	PeriodApprovedSeeds  float64 `json:"periodApprovedSeeds"`
	AllTimeApprovedSeeds float64 `json:"allTimeApprovedSeeds"`
	ApprovedSubmissions  int     `json:"approvedSubmissions"`
}

type wegrowReportTotals struct {
	ApprovedSeeds       float64 `json:"approvedSeeds"`
	ActiveGrowers       int     `json:"activeGrowers"`
	ApprovedSubmissions int     `json:"approvedSubmissions"`
	PendingReview       int     `json:"pendingReview,omitempty"`
	CatalogueCount      int     `json:"catalogueCount,omitempty"`
}

type wegrowReportData struct {
	Window        wegrowPeriodWindow
	PeriodTotals  wegrowReportTotals
	AllTimeTotals wegrowReportTotals
	Items         []wegrowReportRow
}

func resolveWegrowPeriodWindow(ctx context.Context, db *sql.DB, now time.Time, period string) (wegrowPeriodWindow, error) {
	tz := wegrowWIB
	nowWIB := now.In(tz)
	var start, endExclusive time.Time
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "", "active":
		period = "active"
		activePeriod, err := loadWegrowPeriod(ctx, db, nowWIB)
		if err != nil {
			return wegrowPeriodWindow{}, err
		}
		start = activePeriod.StartAt
		endExclusive = activePeriod.EndExclusive
	case "monthly":
		period = "monthly"
		start = time.Date(nowWIB.Year(), nowWIB.Month(), 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(nowWIB.Year(), nowWIB.Month()+1, 1, 0, 0, 0, 0, tz)
	case "quarterly":
		period = "quarterly"
		qm := ((nowWIB.Month()-1)/3)*3 + 1
		start = time.Date(nowWIB.Year(), qm, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(nowWIB.Year(), qm+3, 1, 0, 0, 0, 0, tz)
	case "half-yearly":
		period = "half-yearly"
		m := time.Month(1)
		if nowWIB.Month() > 6 {
			m = 7
		}
		start = time.Date(nowWIB.Year(), m, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(nowWIB.Year(), m+6, 1, 0, 0, 0, 0, tz)
	case "annually":
		period = "annually"
		start = time.Date(nowWIB.Year(), 1, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(nowWIB.Year()+1, 1, 1, 0, 0, 0, 0, tz)
	default:
		period = "all"
	}

	win := wegrowPeriodWindow{
		Period:       period,
		Start:        start,
		EndExclusive: endExclusive,
		Label:        "All Time",
	}
	if !start.IsZero() && !endExclusive.IsZero() {
		win.StartDate = start.Format("2006-01-02")
		win.EndDate = endExclusive.Add(-time.Second).Format("2006-01-02")
		win.Label = fmt.Sprintf("%s (%s s/d %s)", period, win.StartDate, win.EndDate)
	}
	return win, nil
}

func loadWegrowReportData(ctx context.Context, a *auth.Service, period, search, status string) (wegrowReportData, error) {
	now := wegrowNow(a)
	win, err := resolveWegrowPeriodWindow(ctx, a.DB, now, period)
	if err != nil {
		return wegrowReportData{}, err
	}

	var periodTotals wegrowReportTotals
	var allTimeTotals wegrowReportTotals

	if err := a.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(c.approved_seeds), 0),
		       COUNT(DISTINCT CASE WHEN c.approved_seeds > 0 THEN c.owner_id END),
		       COUNT(DISTINCT c.submission_id)
		FROM wegrow_seed_credits c
		JOIN wegrow_submissions s ON s.id = c.submission_id
		LEFT JOIN employee_directory ed ON ed.linked_user_id = c.owner_id AND ed.deleted_at IS NULL
		WHERE s.status = $1
		  AND (ed.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed.join_date)
	`, wegrowStatusApproved).Scan(&allTimeTotals.ApprovedSeeds, &allTimeTotals.ActiveGrowers, &allTimeTotals.ApprovedSubmissions); err != nil {
		return wegrowReportData{}, err
	}

	if win.Period == "all" {
		periodTotals.ApprovedSeeds = allTimeTotals.ApprovedSeeds
		periodTotals.ActiveGrowers = allTimeTotals.ActiveGrowers
		periodTotals.ApprovedSubmissions = allTimeTotals.ApprovedSubmissions
	} else {
		if err := a.DB.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(c.approved_seeds), 0),
			       COUNT(DISTINCT CASE WHEN c.approved_seeds > 0 THEN c.owner_id END),
			       COUNT(DISTINCT c.submission_id)
			FROM wegrow_seed_credits c
			JOIN wegrow_submissions s ON s.id = c.submission_id
			LEFT JOIN employee_directory ed ON ed.linked_user_id = c.owner_id AND ed.deleted_at IS NULL
			WHERE s.status = $1
			  AND s.submitted_at >= $2
			  AND s.submitted_at < $3
			  AND (ed.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed.join_date)
		`, wegrowStatusApproved, win.Start, win.EndExclusive).Scan(&periodTotals.ApprovedSeeds, &periodTotals.ActiveGrowers, &periodTotals.ApprovedSubmissions); err != nil {
			return wegrowReportData{}, err
		}
	}

	if err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM wegrow_submissions WHERE status = $1`, wegrowStatusPending).Scan(&periodTotals.PendingReview); err != nil {
		return wegrowReportData{}, err
	}
	if err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM wegrow_activities WHERE active = true`).Scan(&periodTotals.CatalogueCount); err != nil {
		return wegrowReportData{}, err
	}

	qNorm := strings.TrimSpace(strings.ToLower(search))
	qLike := ""
	if qNorm != "" {
		qLike = "%" + qNorm + "%"
	}
	statusNorm := strings.TrimSpace(status)
	if statusNorm == "" {
		statusNorm = "all"
	}

	var periodDateClause string
	args := []any{wegrowStatusApproved}
	if win.Period != "all" {
		args = append(args, win.Start, win.EndExclusive)
		periodDateClause = " AND s.submitted_at >= $2 AND s.submitted_at < $3"
	}
	qIdx := len(args) + 1
	statusIdx := len(args) + 2
	args = append(args, qLike, statusNorm)

	query := `
	WITH all_credits AS (
		SELECT c.owner_id,
		       COALESCE(SUM(c.approved_seeds), 0) AS all_time_seeds,
		       COUNT(DISTINCT c.submission_id) AS all_time_submissions
		FROM wegrow_seed_credits c
		JOIN wegrow_submissions s ON s.id = c.submission_id
		LEFT JOIN employee_directory ed2 ON ed2.linked_user_id = c.owner_id AND ed2.deleted_at IS NULL
		WHERE s.status = $1
		  AND (ed2.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed2.join_date)
		GROUP BY c.owner_id
	),
	period_credits AS (
		SELECT c.owner_id,
		       COALESCE(SUM(c.approved_seeds), 0) AS period_seeds,
		       COUNT(DISTINCT c.submission_id) AS period_submissions
		FROM wegrow_seed_credits c
		JOIN wegrow_submissions s ON s.id = c.submission_id
		LEFT JOIN employee_directory ed2 ON ed2.linked_user_id = c.owner_id AND ed2.deleted_at IS NULL
		WHERE s.status = $1` + periodDateClause + `
		  AND (ed2.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed2.join_date)
		GROUP BY c.owner_id
	),
	emp_base AS (
		SELECT u.id AS user_id,
		       COALESCE(ed.employee_code, '') AS employee_code,
		       COALESCE(NULLIF(ed.full_name, ''), u.name) AS full_name,
		       COALESCE(ed.department, '') AS department,
		       COALESCE(b.name, '') AS branch_name,
		       COALESCE(NULLIF(ed.employment_status, ''), CASE WHEN u.status = 'Active' THEN 'Active' ELSE 'Inactive' END) AS employment_status,
		       COALESCE(pc.period_seeds, 0) AS period_approved_seeds,
		       COALESCE(ac.all_time_seeds, 0) AS all_time_approved_seeds,
		       COALESCE(` + func() string {
		if win.Period == "all" {
			return "ac.all_time_submissions"
		}
		return "pc.period_submissions"
	}() + `, 0) AS approved_submissions
		FROM users u
		LEFT JOIN employee_directory ed ON ed.linked_user_id = u.id AND ed.deleted_at IS NULL
		LEFT JOIN branches b ON b.id = ed.branch_id
		LEFT JOIN all_credits ac ON ac.owner_id = u.id
		LEFT JOIN period_credits pc ON pc.owner_id = u.id
		WHERE u.system_managed = false
		  AND ((u.status = 'Active' AND (ed.id IS NULL OR ed.employment_status = 'Active')) OR COALESCE(ac.all_time_seeds, 0) > 0 OR COALESCE(pc.period_seeds, 0) > 0)
	)
	SELECT user_id, employee_code, full_name, department, branch_name, employment_status,
	       period_approved_seeds, all_time_approved_seeds, approved_submissions
	FROM emp_base
	WHERE ($` + strconv.Itoa(qIdx) + ` = '' OR lower(full_name || ' ' || employee_code || ' ' || department || ' ' || branch_name) LIKE $` + strconv.Itoa(qIdx) + `)
	  AND ($` + strconv.Itoa(statusIdx) + ` = 'all' OR employment_status = $` + strconv.Itoa(statusIdx) + `)
	ORDER BY period_approved_seeds DESC, all_time_approved_seeds DESC, lower(full_name) ASC, user_id ASC`

	rows, err := a.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return wegrowReportData{}, err
	}
	defer rows.Close()

	items := []wegrowReportRow{}
	for rows.Next() {
		var row wegrowReportRow
		if err := rows.Scan(
			&row.UserID,
			&row.EmployeeCode,
			&row.Name,
			&row.Department,
			&row.BranchName,
			&row.EmploymentStatus,
			&row.PeriodApprovedSeeds,
			&row.AllTimeApprovedSeeds,
			&row.ApprovedSubmissions,
		); err != nil {
			return wegrowReportData{}, err
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return wegrowReportData{}, err
	}

	return wegrowReportData{
		Window:        win,
		PeriodTotals:  periodTotals,
		AllTimeTotals: allTimeTotals,
		Items:         items,
	}, nil
}

func wegrowReport(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.read_verification_queue") && !a.Can(u, "wegrow.verify") && !a.Can(u, "wegrow.configure") && !a.Can(u, "wegrow.export") {
		fail(c, 403, "Akses laporan WeGrow tidak diizinkan.")
		return
	}
	data, err := loadWegrowReportData(c, a, c.DefaultQuery("period", "active"), c.Query("q"), c.DefaultQuery("status", "all"))
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{
		"period": data.Window.Period,
		"periodWindow": gin.H{
			"startDate": data.Window.StartDate,
			"endDate":   data.Window.EndDate,
			"label":     data.Window.Label,
		},
		"periodTotals":  data.PeriodTotals,
		"allTimeTotals": data.AllTimeTotals,
		"items":         data.Items,
	})
}

func wegrowExport(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.export") {
		fail(c, 403, "Akses ekspor WeGrow CSV tidak diizinkan.")
		return
	}
	period := c.DefaultQuery("period", "active")
	search := c.Query("q")
	status := c.DefaultQuery("status", "all")

	data, err := loadWegrowReportData(c, a, period, search, status)
	if err != nil {
		_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.export_failed','wegrow','wegrow_export',$3,$4)`,
			ksuid.New().String(), u.ID, period, fmt.Sprintf("Ekspor WeGrow CSV oleh %s gagal: backend query error.", u.Name))
		writeError(c, err)
		return
	}

	buffer := &bytes.Buffer{}
	buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(buffer)
	header := []string{
		"Period",
		"Employee Code",
		"Employee Name",
		"Department",
		"Branch",
		"Employment Status",
		"Period Approved Seeds",
		"All-Time Approved Seeds",
		"Approved Submissions",
	}
	if err = w.Write(header); err != nil {
		writeError(c, err)
		return
	}
	for _, row := range data.Items {
		record := []string{
			csvSafe(data.Window.Label),
			csvSafe(row.EmployeeCode),
			csvSafe(row.Name),
			csvSafe(row.Department),
			csvSafe(row.BranchName),
			csvSafe(row.EmploymentStatus),
			strconv.FormatFloat(row.PeriodApprovedSeeds, 'f', 2, 64),
			strconv.FormatFloat(row.AllTimeApprovedSeeds, 'f', 2, 64),
			strconv.Itoa(row.ApprovedSubmissions),
		}
		if err = w.Write(record); err != nil {
			writeError(c, err)
			return
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		writeError(c, err)
		return
	}

	nowWIB := wegrowNow(a).In(wegrowWIB)
	rowCount := len(data.Items)
	summary := fmt.Sprintf("Ekspor WeGrow CSV oleh %s (%s) pada %s untuk periode %s (status=%s, rows=%d).",
		u.Name, u.ID, nowWIB.Format(time.RFC3339), data.Window.Label, status, rowCount)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.export_succeeded','wegrow','wegrow_export',$3,$4)`,
		ksuid.New().String(), u.ID, data.Window.Period, summary)

	filename := fmt.Sprintf("wegrow_seeds_%s_%s.csv", data.Window.Period, nowWIB.Format("20060102"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Export-Rows", strconv.Itoa(rowCount))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buffer.Bytes())
}
