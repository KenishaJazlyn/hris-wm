package routes

import (
	"time"

	"github.com/gin-gonic/gin"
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

func attendanceReport(c *gin.Context, a *auth.Service) {
	month, end, valid := attendanceRange(c)
	if !valid {
		return
	}
	u, _ := current(c)
	if err := materializeFixedShifts(c, a.DB, month+"-01", end, u.ID); err != nil {
		writeError(c, err)
		return
	}
	branch := c.Query("branch")
	if branch != "" {
		var exists bool
		err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1)`, branch).Scan(&exists)
		if err != nil {
			writeError(c, err)
			return
		}
		if !exists {
			fail(c, 400, "Cabang tidak ditemukan.")
			return
		}
	}
	rows, err := a.DB.QueryContext(c, `SELECT s.employee_id,u.name,s.work_date::text,s.branch_id,b.name,
 COALESCE(to_char(s.start_time,'HH24:MI'),''),COALESCE(to_char(s.end_time,'HH24:MI'),''),s.is_off,
 COALESCE((SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='IN' AND x.status='Approved' LIMIT 1),
          (SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='IN' LIMIT 1),''),
 COALESCE((SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='OUT' AND x.status='Approved' LIMIT 1),
          (SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='OUT' LIMIT 1),''),
 CASE WHEN EXISTS(SELECT 1 FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='OUT' AND x.status='Approved') THEN '' ELSE COALESCE((SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD') FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='OUT' LIMIT 1),'') END
 FROM attendance_effective_shifts s JOIN users u ON u.id=s.employee_id JOIN branches b ON b.id=s.branch_id
 WHERE s.work_date >= $1::date AND s.work_date < $2::date AND ($3='' OR s.branch_id=$3)
 ORDER BY s.work_date,u.name LIMIT 10000`, month+"-01", end, branch)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []attendanceReportRow{}
	employeeTotals := map[string]*attendanceMonthlyEmployee{}
	summary := map[string]int{"Complete": 0, "Pending": 0, "Absent": 0, "Missing In": 0, "Missing Out": 0, "Off": 0}
	for rows.Next() {
		var x attendanceReportRow
		var outDate string
		err = rows.Scan(&x.EmployeeID, &x.EmployeeName, &x.WorkDate, &x.BranchID, &x.BranchName, &x.ShiftStart, &x.ShiftEnd, &x.Off, &x.ClockIn, &x.ClockOut, &outDate)
		if err != nil {
			writeError(c, err)
			return
		}
		x.Status = attendanceDayStatus(x.Off, x.WorkDate, attendanceToday(), x.ClockIn, x.ClockOut)
		x.Late = !x.Off && isClockInLateHHMM(x.ShiftStart, x.ClockIn)
		x.EarlyOut = !x.Off && isClockOutEarlyHHMM(x.WorkDate, x.ShiftStart, x.ShiftEnd, x.ClockOut, outDate)
		summary[x.Status]++
		total := employeeTotals[x.EmployeeID]
		if total == nil {
			total = &attendanceMonthlyEmployee{EmployeeID: x.EmployeeID, EmployeeName: x.EmployeeName, BranchID: x.BranchID, BranchName: x.BranchName}
			employeeTotals[x.EmployeeID] = total
		}
		if x.Late {
			total.Late++
		}
		if x.EarlyOut {
			total.EarlyOut++
		}
		switch x.Status {
		case "Off":
			total.Off++
		case "Complete":
			total.Workdays++
			total.Present++
		case "Absent":
			total.Workdays++
			total.Absent++
		case "Missing In", "Missing Out":
			total.Workdays++
			total.Incomplete++
		}
		// Late and Early Out require approved business thresholds; until then report these as unavailable, not zero.
		items = append(items, x)
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	totals := make([]attendanceMonthlyEmployee, 0, len(employeeTotals))
	for _, total := range employeeTotals {
		totals = append(totals, *total)
	}
	ok(c, gin.H{"month": month, "branchId": branch, "items": items, "summary": summary, "monthlyEmployees": totals, "metricsAvailable": gin.H{"late": true, "earlyOut": true, "unscheduled": false}, "truncated": len(items) == 10000})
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
