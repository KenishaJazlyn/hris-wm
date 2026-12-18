package routes

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type attendanceReportRow struct {
	EmployeeID   string `json:"employeeId"`
	EmployeeName string `json:"employeeName"`
	WorkDate     string `json:"workDate"`
	BranchID     string `json:"branchId"`
	BranchName   string `json:"branchName"`
	ShiftStart   string `json:"shiftStart"`
	ShiftEnd     string `json:"shiftEnd"`
	Off          bool   `json:"off"`
	Scheduled    bool   `json:"scheduled"`
	Unscheduled  bool   `json:"unscheduled"`
	ClockIn      string `json:"clockIn"`
	ClockOut     string `json:"clockOut"`
	Status       string `json:"status"`
	Late         bool   `json:"late"`
	EarlyOut     bool   `json:"earlyOut"`
}

type attendanceMonthlyEmployee struct {
	EmployeeID   string `json:"employeeId"`
	EmployeeName string `json:"employeeName"`
	BranchID     string `json:"branchId"`
	BranchName   string `json:"branchName"`
	Workdays     int    `json:"workdays"`
	Present      int    `json:"present"`
	Late         int    `json:"late"`
	EarlyOut     int    `json:"earlyOut"`
	Absent       int    `json:"absent"`
	Off          int    `json:"off"`
	Incomplete   int    `json:"incomplete"`
	Unscheduled  int    `json:"unscheduled"`
}

type attendanceReportData struct {
	Month            string
	BranchID         string
	EmployeeID       string
	Items            []attendanceReportRow
	Summary          map[string]int
	MonthlyEmployees []attendanceMonthlyEmployee
	Truncated        bool
}

func isClockInLateHHMM(shiftStart, clockIn string) bool {
	if shiftStart == "" || clockIn == "" {
		return false
	}
	start, e1 := time.Parse("15:04", shiftStart)
	in, e2 := time.Parse("15:04", clockIn)
	if e1 != nil || e2 != nil {
		return false
	}
	return in.After(start.Add(attendanceLateGraceMinutes * time.Minute))
}

func isClockOutEarlyHHMM(workDate, shiftStart, shiftEnd, clockOut, outDate string) bool {
	if workDate == "" || shiftStart == "" || shiftEnd == "" || clockOut == "" {
		return false
	}
	loc := attendanceZone()
	endAt, err := time.ParseInLocation("2006-01-02 15:04", workDate+" "+shiftEnd, loc)
	if err != nil {
		return false
	}
	if shiftEnd < shiftStart {
		endAt = endAt.AddDate(0, 0, 1)
	}
	if outDate == "" {
		outDate = workDate
		if shiftEnd < shiftStart && clockOut < shiftStart {
			outDate = endAt.Format("2006-01-02")
		}
	}
	outAt, err := time.ParseInLocation("2006-01-02 15:04", outDate+" "+clockOut, loc)
	if err != nil {
		return false
	}
	return outAt.Before(endAt)
}

func attendanceDayStatus(off bool, workDate, today, in, out string) string {
	if off {
		return "Off"
	}
	if in != "" && out != "" {
		return "Complete"
	}
	if workDate >= today {
		return "Pending"
	}
	if in == "" && out == "" {
		return "Absent"
	}
	if in == "" {
		return "Missing In"
	}
	return "Missing Out"
}

func attendanceDayStatusForReport(hasShift, off bool, workDate, today, in, out string) string {
	hasPresent := in != "" || out != ""
	if !hasShift {
		if hasPresent {
			return "Unscheduled"
		}
		return "Pending"
	}
	return attendanceDayStatus(off, workDate, today, in, out)
}

func validateAttendanceReportFilters(c *gin.Context, a *auth.Service) (month, end, branch, employee string, valid bool) {
	month, end, valid = attendanceRange(c)
	if !valid {
		return "", "", "", "", false
	}
	branch = strings.TrimSpace(c.Query("branch"))
	if branch != "" {
		var exists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1)`, branch).Scan(&exists); err != nil {
			writeError(c, err)
			return "", "", "", "", false
		}
		if !exists {
			fail(c, 400, "Cabang tidak ditemukan.")
			return "", "", "", "", false
		}
	}
	employee = strings.TrimSpace(c.Query("employee"))
	if employee != "" {
		var exists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, employee).Scan(&exists); err != nil {
			writeError(c, err)
			return "", "", "", "", false
		}
		if !exists {
			fail(c, 400, "Karyawan tidak ditemukan.")
			return "", "", "", "", false
		}
	}
	return month, end, branch, employee, true
}

func loadAttendanceReportData(c *gin.Context, a *auth.Service, actorID, month, end, branch, employee string) (*attendanceReportData, error) {
	if err := materializeFixedShifts(c, a.DB, month+"-01", end, actorID); err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(c, `WITH day_keys AS (
 SELECT employee_id, work_date FROM attendance_effective_shifts WHERE work_date >= $1::date AND work_date < $2::date
 UNION
 SELECT employee_id, work_date FROM attendance_events WHERE work_date >= $1::date AND work_date < $2::date
 UNION
 SELECT employee_id, work_date FROM attendance_corrections WHERE work_date >= $1::date AND work_date < $2::date AND status='Approved'
),
resolved AS (
 SELECT
  k.employee_id AS user_id,
  COALESCE(NULLIF(d.employee_code, ''), u.id) AS employee_code,
  u.name AS employee_name,
  k.work_date,
  COALESCE(
   s.branch_id,
   (SELECT e.branch_id FROM attendance_events e WHERE e.employee_id=k.employee_id AND e.work_date=k.work_date ORDER BY e.occurred_at ASC LIMIT 1),
   d.branch_id,
   ''
  ) AS branch_id,
  (s.employee_id IS NOT NULL) AS has_shift,
  COALESCE(to_char(s.start_time,'HH24:MI'),'') AS shift_start,
  COALESCE(to_char(s.end_time,'HH24:MI'),'') AS shift_end,
  COALESCE(s.is_off, false) AS is_off,
  COALESCE(
   (SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=k.employee_id AND x.work_date=k.work_date AND x.event_type='IN' AND x.status='Approved' LIMIT 1),
   (SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=k.employee_id AND e.work_date=k.work_date AND e.event_type='IN' LIMIT 1),
   ''
  ) AS clock_in,
  COALESCE(
   (SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=k.employee_id AND x.work_date=k.work_date AND x.event_type='OUT' AND x.status='Approved' LIMIT 1),
   (SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=k.employee_id AND e.work_date=k.work_date AND e.event_type='OUT' LIMIT 1),
   ''
  ) AS clock_out,
  CASE
   WHEN EXISTS(SELECT 1 FROM attendance_corrections x WHERE x.employee_id=k.employee_id AND x.work_date=k.work_date AND x.event_type='OUT' AND x.status='Approved') THEN ''
   ELSE COALESCE((SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD') FROM attendance_events e WHERE e.employee_id=k.employee_id AND e.work_date=k.work_date AND e.event_type='OUT' LIMIT 1),'')
  END AS out_date
 FROM day_keys k
 JOIN users u ON u.id=k.employee_id
 LEFT JOIN employee_directory d ON d.linked_user_id=u.id AND d.deleted_at IS NULL
 LEFT JOIN attendance_effective_shifts s ON s.employee_id=k.employee_id AND s.work_date=k.work_date
)
SELECT r.user_id, r.employee_code, r.employee_name, r.work_date::text, r.branch_id, COALESCE(b.name, ''),
 r.has_shift, r.shift_start, r.shift_end, r.is_off, r.clock_in, r.clock_out, r.out_date
FROM resolved r
LEFT JOIN branches b ON b.id=r.branch_id
WHERE ($3='' OR r.branch_id=$3) AND ($4='' OR r.user_id=$4)
ORDER BY r.work_date, r.employee_name, r.employee_code
LIMIT 10000`, month+"-01", end, branch, employee)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	today := attendanceToday()
	items := []attendanceReportRow{}
	employeeTotals := map[string]*attendanceMonthlyEmployee{}
	summary := map[string]int{"Complete": 0, "Pending": 0, "Absent": 0, "Missing In": 0, "Missing Out": 0, "Off": 0, "Unscheduled": 0}
	for rows.Next() {
		var userID, outDate string
		var hasShift bool
		var x attendanceReportRow
		err = rows.Scan(&userID, &x.EmployeeID, &x.EmployeeName, &x.WorkDate, &x.BranchID, &x.BranchName, &hasShift, &x.ShiftStart, &x.ShiftEnd, &x.Off, &x.ClockIn, &x.ClockOut, &outDate)
		if err != nil {
			return nil, err
		}
		hasPresent := x.ClockIn != "" || x.ClockOut != ""
		hasComplete := x.ClockIn != "" && x.ClockOut != ""
		x.Scheduled = hasShift && !x.Off
		x.Unscheduled = hasPresent && (!hasShift || x.Off)
		x.Status = attendanceDayStatusForReport(hasShift, x.Off, x.WorkDate, today, x.ClockIn, x.ClockOut)
		x.Late = x.Scheduled && isClockInLateHHMM(x.ShiftStart, x.ClockIn)
		x.EarlyOut = x.Scheduled && isClockOutEarlyHHMM(x.WorkDate, x.ShiftStart, x.ShiftEnd, x.ClockOut, outDate)
		summary[x.Status]++

		total := employeeTotals[userID]
		if total == nil {
			total = &attendanceMonthlyEmployee{EmployeeID: x.EmployeeID, EmployeeName: x.EmployeeName, BranchID: x.BranchID, BranchName: x.BranchName}
			employeeTotals[userID] = total
		}
		if x.Scheduled && x.WorkDate <= today {
			total.Workdays++
		}
		if hasPresent {
			total.Present++
		}
		if x.Late {
			total.Late++
		}
		if x.EarlyOut {
			total.EarlyOut++
		}
		if x.Scheduled && !hasPresent && x.WorkDate < today {
			total.Absent++
		}
		if hasShift && x.Off {
			total.Off++
		}
		if hasPresent && !hasComplete && x.WorkDate < today {
			total.Incomplete++
		}
		if x.Unscheduled {
			total.Unscheduled++
		}
		items = append(items, x)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	totals := make([]attendanceMonthlyEmployee, 0, len(employeeTotals))
	for _, total := range employeeTotals {
		totals = append(totals, *total)
	}
	sort.Slice(totals, func(i, j int) bool {
		if totals[i].EmployeeName != totals[j].EmployeeName {
			return totals[i].EmployeeName < totals[j].EmployeeName
		}
		return totals[i].EmployeeID < totals[j].EmployeeID
	})

	return &attendanceReportData{
		Month:            month,
		BranchID:         branch,
		EmployeeID:       employee,
		Items:            items,
		Summary:          summary,
		MonthlyEmployees: totals,
		Truncated:        len(items) == 10000,
	}, nil
}

func attendanceReport(c *gin.Context, a *auth.Service) {
	month, end, branch, employee, valid := validateAttendanceReportFilters(c, a)
	if !valid {
		return
	}
	u, _ := current(c)
	data, err := loadAttendanceReportData(c, a, u.ID, month, end, branch, employee)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{
		"month":            data.Month,
		"branchId":         data.BranchID,
		"employeeId":       data.EmployeeID,
		"items":            data.Items,
		"summary":          data.Summary,
		"monthlyEmployees": data.MonthlyEmployees,
		"metricsAvailable": gin.H{"late": true, "earlyOut": true, "unscheduled": true},
		"truncated":        data.Truncated,
	})
}

func attendanceReportExport(c *gin.Context, a *auth.Service) {
	month, end, branch, employee, valid := validateAttendanceReportFilters(c, a)
	if !valid {
		return
	}
	u, _ := current(c)
	data, err := loadAttendanceReportData(c, a, u.ID, month, end, branch, employee)
	if err != nil {
		_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.report_export_failed','attendance','attendance_report',$3,$4)`,
			ksuid.New().String(), u.ID, month, fmt.Sprintf("Ekspor Attendance Report CSV oleh %s gagal: backend query error.", u.Name))
		writeError(c, err)
		return
	}
	if data.Truncated {
		fail(c, 422, "Hasil mencapai batas 10.000 baris. Saring berdasarkan cabang atau karyawan sebelum mengunduh CSV.")
		return
	}

	buffer := &bytes.Buffer{}
	buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(buffer)
	header := []string{"Employee ID", "Employee", "Branch", "Workdays", "Present", "Late", "Early Out", "Absent", "Off", "Incomplete", "Unscheduled"}
	if err = w.Write(header); err != nil {
		writeError(c, err)
		return
	}
	for _, row := range data.MonthlyEmployees {
		record := []string{
			csvSafe(row.EmployeeID),
			csvSafe(row.EmployeeName),
			csvSafe(row.BranchName),
			strconv.Itoa(row.Workdays),
			strconv.Itoa(row.Present),
			strconv.Itoa(row.Late),
			strconv.Itoa(row.EarlyOut),
			strconv.Itoa(row.Absent),
			strconv.Itoa(row.Off),
			strconv.Itoa(row.Incomplete),
			strconv.Itoa(row.Unscheduled),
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

	rowCount := len(data.MonthlyEmployees)
	branchLabel := branch
	if branchLabel == "" {
		branchLabel = "all"
	}
	employeeLabel := employee
	if employeeLabel == "" {
		employeeLabel = "all"
	}
	after, _ := json.Marshal(gin.H{
		"month":      month,
		"branchId":   branch,
		"employeeId": employee,
		"rowCount":   rowCount,
	})
	summary := fmt.Sprintf("Ekspor Attendance Report CSV oleh %s (%s) untuk bulan %s (branch=%s, employee=%s, rows=%d).",
		u.Name, u.ID, month, branchLabel, employeeLabel, rowCount)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'attendance.report_exported','attendance','attendance_report',$3,$4,$5)`,
		ksuid.New().String(), u.ID, month, after, summary)

	filename := fmt.Sprintf("attendance-summary-%s.csv", month)
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Export-Rows", strconv.Itoa(rowCount))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buffer.Bytes())
}

type attendanceLogRow struct {
	ID           string    `json:"id"`
	EmployeeID   string    `json:"employeeId"`
	EmployeeName string    `json:"employeeName"`
	WorkDate     string    `json:"workDate"`
	BranchID     string    `json:"branchId"`
	BranchName   string    `json:"branchName"`
	Type         string    `json:"type"`
	At           time.Time `json:"at"`
	DistanceM    int       `json:"distanceM"`
	AccuracyM    float64   `json:"accuracyM"`
}

func attendanceLogs(c *gin.Context, a *auth.Service) {
	date := c.Query("date")
	if date != "" && !attendanceDate(date) {
		fail(c, 400, "Tanggal tidak valid.")
		return
	}
	branch := c.Query("branch")
	if branch != "" {
		var exists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1)`, branch).Scan(&exists); err != nil {
			writeError(c, err)
			return
		}
		if !exists {
			fail(c, 400, "Cabang tidak ditemukan.")
			return
		}
	}
	rows, err := a.DB.QueryContext(c, `SELECT e.id,e.employee_id,u.name,e.work_date::text,e.branch_id,b.name,e.event_type,e.occurred_at,e.distance_m,e.accuracy_m
 FROM attendance_events e JOIN users u ON u.id=e.employee_id JOIN branches b ON b.id=e.branch_id
 WHERE ($1='' OR e.work_date=$1::date) AND ($2='' OR e.branch_id=$2)
 ORDER BY e.occurred_at DESC LIMIT 10000`, date, branch)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []attendanceLogRow{}
	for rows.Next() {
		var item attendanceLogRow
		if err = rows.Scan(&item.ID, &item.EmployeeID, &item.EmployeeName, &item.WorkDate, &item.BranchID, &item.BranchName, &item.Type, &item.At, &item.DistanceM, &item.AccuracyM); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items, "truncated": len(items) == 10000})
}
