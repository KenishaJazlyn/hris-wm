package routes

import (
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
 COALESCE((SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='IN' LIMIT 1),
          (SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='IN' AND x.status='Approved' LIMIT 1),''),
 COALESCE((SELECT to_char(e.occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='OUT' LIMIT 1),
          (SELECT to_char(x.requested_time,'HH24:MI') FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='OUT' AND x.status='Approved' LIMIT 1),'')
 FROM attendance_shifts s JOIN users u ON u.id=s.employee_id JOIN branches b ON b.id=s.branch_id LEFT JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date
 WHERE (p.status='Published' OR s.source='fixed') AND s.work_date >= $1::date AND s.work_date < $2::date AND ($3='' OR s.branch_id=$3)
 ORDER BY s.work_date,u.name LIMIT 10000`, month+"-01", end, branch)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []attendanceReportRow{}
	summary := map[string]int{"Complete": 0, "Pending": 0, "Absent": 0, "Missing In": 0, "Missing Out": 0, "Off": 0}
	for rows.Next() {
		var x attendanceReportRow
		err = rows.Scan(&x.EmployeeID, &x.EmployeeName, &x.WorkDate, &x.BranchID, &x.BranchName, &x.ShiftStart, &x.ShiftEnd, &x.Off, &x.ClockIn, &x.ClockOut)
		if err != nil {
			writeError(c, err)
			return
		}
		x.Status = attendanceDayStatus(x.Off, x.WorkDate, attendanceToday(), x.ClockIn, x.ClockOut)
		summary[x.Status]++
		items = append(items, x)
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"month": month, "branchId": branch, "items": items, "summary": summary, "truncated": len(items) == 10000})
}
