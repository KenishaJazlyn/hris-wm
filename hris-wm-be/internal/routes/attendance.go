package routes

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type attendanceShift struct {
	ID           string `json:"id"`
	EmployeeID   string `json:"employeeId"`
	EmployeeName string `json:"employeeName"`
	WorkDate     string `json:"workDate"`
	BranchID     string `json:"branchId"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Off          bool   `json:"off"`
	Version      int    `json:"version"`
}

func attendanceRoles(u auth.User) (hr, admin bool) {
	for _, role := range u.Roles {
		hr = hr || role == "hr_staff" || role == "hr"
		admin = admin || role == "superadmin" || role == "admin"
	}
	return hr, admin
}

func attendanceAccess(a *auth.Service, permission string, management bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _ := current(c)
		hr, admin := attendanceRoles(u)
		if !(hr || admin == management) || !a.Can(u, permission) {
			fail(c, 403, "Akses tidak diizinkan.")
			c.Abort()
			return
		}
		c.Next()
	}
}

func registerAttendanceRoutes(r *gin.RouterGroup, a *auth.Service) {
	r.GET("/attendance/shift-types", requirePermission(a, "system.shifts.view"), func(c *gin.Context) { attendanceShiftTypes(c, a) })
	r.POST("/attendance/shift-types", requirePermission(a, "system.shifts.create"), func(c *gin.Context) { attendanceCreateShiftType(c, a) })
	r.PATCH("/attendance/shift-types/:id", requirePermission(a, "system.shifts.edit"), func(c *gin.Context) { attendanceUpdateShiftType(c, a) })
	r.GET("/attendance/employees", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceEmployees(c, a) })
	r.GET("/attendance/me", attendanceAccess(a, "attendance.read_own", false), func(c *gin.Context) { attendanceMe(c, a) })
	r.GET("/attendance/shifts", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceShifts(c, a) })
	r.PUT("/attendance/shifts", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceSaveShift(c, a) })
	r.POST("/attendance/shifts/draft", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceSaveDraft(c, a) })
	r.POST("/attendance/shifts/import", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceImportShifts(c, a) })
	r.GET("/attendance/locations", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceLocations(c, a) })
	r.GET("/attendance/locations/:branch/qr", attendanceAccess(a, "attendance.qr.view", true), func(c *gin.Context) { attendanceLocationQR(c, a) })
	r.POST("/attendance/corrections/batch", attendanceAccess(a, "attendance.correct", false), func(c *gin.Context) { attendanceCreateCorrectionsBatch(c, a) })
	r.PUT("/attendance/locations/:branch", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceSaveLocation(c, a) })
	r.POST("/attendance/clock/preview", attendanceAccess(a, "attendance.clock", false), func(c *gin.Context) { attendanceClockPreview(c, a) })
	r.POST("/attendance/clock", attendanceAccess(a, "attendance.clock", false), func(c *gin.Context) { attendanceClock(c, a) })
	r.GET("/attendance/corrections", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceCorrections(c, a, true) })
	r.POST("/attendance/corrections", attendanceAccess(a, "attendance.correct", false), func(c *gin.Context) { attendanceCreateCorrection(c, a) })
	r.POST("/attendance/corrections/:id/decision", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceDecision(c, a) })
	r.POST("/attendance/corrections/:id/cancel", attendanceAccess(a, "attendance.correct", false), func(c *gin.Context) { attendanceCancelCorrection(c, a) })
	r.GET("/attendance/corrections/:id/events", func(c *gin.Context) { attendanceCorrectionHistory(c, a) })
	r.GET("/attendance/report", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceReport(c, a) })
	r.GET("/attendance/report/export", attendanceAccess(a, "attendance.export", true), func(c *gin.Context) { attendanceReportExport(c, a) })
	r.GET("/attendance/logs", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceLogs(c, a) })
	r.GET("/attendance/periods", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendancePeriods(c, a) })
	r.GET("/attendance/periods/:id/publish-preview", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendancePublishPreview(c, a) })
	r.POST("/attendance/periods/:id/publish", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendancePublishPeriod(c, a) })
}

func attendanceEmployees(c *gin.Context, a *auth.Service) {
	items := []gin.H{}
	rows, err := a.DB.QueryContext(c, `SELECT u.id,d.id,COALESCE(NULLIF(d.employee_code,''),u.id),d.full_name,COALESCE(d.branch_id, ''),COALESCE(d.join_date::text, ''),COALESCE(d.resignation_date::text, '') FROM employee_directory d JOIN users u ON u.id=d.linked_user_id WHERE u.status='Active' AND d.employment_status='Active' AND d.deleted_at IS NULL AND NOT u.system_managed ORDER BY d.full_name LIMIT 1000`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	dirIDs := []string{}
	itemByDir := map[string]gin.H{}
	for rows.Next() {
		var id, dirID, employeeCode, name, branchID, joinDate, resignDate string
		if rows.Scan(&id, &dirID, &employeeCode, &name, &branchID, &joinDate, &resignDate) != nil {
			fail(c, 500, "Gagal membaca karyawan.")
			return
		}
		entry := gin.H{
			"id":              id,
			"employeeCode":    employeeCode,
			"name":            name,
			"branchId":        branchID,
			"joinDate":        joinDate,
			"resignationDate": resignDate,
			"transfers":       []branchTransferWindow{},
		}
		items = append(items, entry)
		dirIDs = append(dirIDs, dirID)
		itemByDir[dirID] = entry
	}
	if rows.Err() != nil {
		fail(c, 500, "Gagal membaca karyawan.")
		return
	}
	if len(dirIDs) > 0 {
		tRows, tErr := a.DB.QueryContext(c, `SELECT employee_id, from_branch_id, to_branch_id, effective_date::text, status FROM employee_branch_transfers WHERE status IN ('Scheduled','Applied') ORDER BY effective_date ASC, created_at ASC`)
		if tErr == nil {
			defer tRows.Close()
			for tRows.Next() {
				var empDirID string
				var w branchTransferWindow
				if tRows.Scan(&empDirID, &w.FromBranchID, &w.ToBranchID, &w.EffectiveDate, &w.Status) == nil {
					if entry, found := itemByDir[empDirID]; found {
						entry["transfers"] = append(entry["transfers"].([]branchTransferWindow), w)
					}
				}
			}
		}
	}
	ok(c, items)
}

func attendanceDate(s string) bool {
	d, e := time.Parse("2006-01-02", s)
	return e == nil && d.Format("2006-01-02") == s
}
func attendanceMonth(s string) bool {
	d, e := time.Parse("2006-01", s)
	return e == nil && d.Format("2006-01") == s
}
func attendanceTime(s string) bool {
	t, e := time.Parse("15:04", s)
	return e == nil && t.Format("15:04") == s
}
func attendanceZone() *time.Location {
	z, e := time.LoadLocation("Asia/Jakarta")
	if e != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return z
}
const attendanceLateGraceMinutes = 0

func attendanceToday() string { return time.Now().In(attendanceZone()).Format("2006-01-02") }

func isClockInLate(workDate, shiftStart string, at time.Time) bool {
	if workDate == "" || shiftStart == "" {
		return false
	}
	startAt, err := time.ParseInLocation("2006-01-02 15:04", workDate+" "+shiftStart, attendanceZone())
	if err != nil {
		return false
	}
	return at.In(attendanceZone()).After(startAt.Add(attendanceLateGraceMinutes * time.Minute))
}

func isClockOutEarly(workDate, shiftStart, shiftEnd string, at time.Time) bool {
	if workDate == "" || shiftStart == "" || shiftEnd == "" {
		return false
	}
	endAt, err := time.ParseInLocation("2006-01-02 15:04", workDate+" "+shiftEnd, attendanceZone())
	if err != nil {
		return false
	}
	if shiftEnd < shiftStart {
		endAt = endAt.AddDate(0, 0, 1)
	}
	return at.In(attendanceZone()).Before(endAt)
}
func attendanceRange(c *gin.Context) (string, string, bool) {
	m := c.DefaultQuery("month", attendanceToday()[:7])
	if !attendanceMonth(m) {
		fail(c, 400, "Bulan tidak valid.")
		return "", "", false
	}
	d, _ := time.Parse("2006-01", m)
	return m, d.AddDate(0, 1, 0).Format("2006-01-02"), true
}

func attendanceMe(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	m, end, valid := attendanceRange(c)
	if !valid {
		return
	}
	if err := materializeFixedShifts(c, a.DB, m+"-01", end, u.ID); err != nil {
		writeError(c, err)
		return
	}
	shifts := []gin.H{}
	shiftByDate := map[string]struct{ start, end string }{}
	rows, err := a.DB.QueryContext(c, `SELECT s.id,s.work_date::text,s.branch_id,b.name,COALESCE(to_char(s.start_time,'HH24:MI'),''),COALESCE(to_char(s.end_time,'HH24:MI'),''),s.is_off,s.version,COALESCE(l.radius_m,0) FROM attendance_effective_shifts s JOIN branches b ON b.id=s.branch_id LEFT JOIN attendance_locations l ON l.branch_id=s.branch_id WHERE s.employee_id=$1 AND s.work_date >= $2::date AND s.work_date < $3::date ORDER BY s.work_date`, u.ID, m+"-01", end)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, date, branch, name, start, finish string
		var off bool
		var version, radius int
		if rows.Scan(&id, &date, &branch, &name, &start, &finish, &off, &version, &radius) != nil {
			fail(c, 500, "Gagal membaca jadwal.")
			return
		}
		shiftByDate[date] = struct{ start, end string }{start: start, end: finish}
		shifts = append(shifts, gin.H{"id": id, "workDate": date, "branchId": branch, "branchName": name, "start": start, "end": finish, "off": off, "version": version, "radiusM": radius})
	}
	if rows.Err() != nil {
		fail(c, 500, "Gagal membaca jadwal.")
		return
	}
	events := []gin.H{}
	er, err := a.DB.QueryContext(c, `SELECT id,work_date::text,event_type,occurred_at,branch_id,distance_m FROM attendance_events WHERE employee_id=$1 AND work_date >= $2::date AND work_date < $3::date ORDER BY occurred_at`, u.ID, m+"-01", end)
	if err != nil {
		writeError(c, err)
		return
	}
	defer er.Close()
	for er.Next() {
		var id, date, typ, branch string
		var at time.Time
		var distance int
		if er.Scan(&id, &date, &typ, &at, &branch, &distance) != nil {
			fail(c, 500, "Gagal membaca presensi.")
			return
		}
		shift := shiftByDate[date]
		events = append(events, gin.H{
			"id":        id,
			"workDate":  date,
			"type":      typ,
			"at":        at,
			"branchId":  branch,
			"distanceM": distance,
			"late":      typ == "IN" && isClockInLate(date, shift.start, at),
			"earlyOut":  typ == "OUT" && isClockOutEarly(date, shift.start, shift.end, at),
		})
	}
	if er.Err() != nil {
		fail(c, 500, "Gagal membaca presensi.")
		return
	}
	attendanceCorrections(c, a, false, gin.H{"month": m, "shifts": shifts, "events": events})
}

func attendanceCorrections(c *gin.Context, a *auth.Service, review bool, extra ...gin.H) {
	u, _ := current(c)
	items := []gin.H{}
	query := `SELECT x.id,x.employee_id,usr.name,COALESCE(b.name,''),x.work_date::text,x.event_type,to_char(x.requested_time,'HH24:MI'),x.reason,x.status,x.version,COALESCE(x.review_note,''),COALESCE(rev.name,''),x.reviewed_at,x.created_at
 FROM attendance_corrections x
 JOIN users usr ON usr.id=x.employee_id
 LEFT JOIN users rev ON rev.id=x.reviewer_id
 LEFT JOIN attendance_effective_shifts s ON s.employee_id=x.employee_id AND s.work_date=x.work_date
 LEFT JOIN employee_directory d ON d.linked_user_id=x.employee_id AND d.deleted_at IS NULL
 LEFT JOIN branches b ON b.id=COALESCE(s.branch_id,d.branch_id)`
	args := []any{}
	if review {
		query += ` ORDER BY CASE x.status WHEN 'Pending' THEN 0 ELSE 1 END,x.created_at DESC LIMIT 200`
	} else {
		query += ` WHERE x.employee_id=$1 ORDER BY x.created_at DESC LIMIT 100`
		args = append(args, u.ID)
	}
	rows, err := a.DB.QueryContext(c, query, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, employee, name, branchName, date, typ, requested, reason, status, note, reviewerName string
		var version int
		var reviewedAt sql.NullTime
		var created time.Time
		if rows.Scan(&id, &employee, &name, &branchName, &date, &typ, &requested, &reason, &status, &version, &note, &reviewerName, &reviewedAt, &created) != nil {
			fail(c, 500, "Gagal membaca koreksi.")
			return
		}
		var reviewedAtVal any
		if reviewedAt.Valid {
			reviewedAtVal = reviewedAt.Time
		}
		items = append(items, gin.H{"id": id, "employeeId": employee, "employeeName": name, "branchName": branchName, "workDate": date, "type": typ, "requestedTime": requested, "reason": reason, "status": status, "version": version, "reviewNote": note, "reviewerName": reviewerName, "reviewedAt": reviewedAtVal, "createdAt": created})
	}
	if rows.Err() != nil {
		fail(c, 500, "Gagal membaca koreksi.")
		return
	}
	if len(extra) > 0 {
		extra[0]["corrections"] = items
		ok(c, extra[0])
	} else {
		ok(c, gin.H{"items": items})
	}
}

func attendanceShifts(c *gin.Context, a *auth.Service) {
	m, end, valid := attendanceRange(c)
	if !valid {
		return
	}
	u, _ := current(c)
	if err := materializeFixedShifts(c, a.DB, m+"-01", end, u.ID); err != nil {
		writeError(c, err)
		return
	}
	branch := c.Query("branch")
	items := []gin.H{}
	query := `SELECT s.id,s.employee_id,u.name,s.work_date::text,s.branch_id,COALESCE(to_char(s.start_time,'HH24:MI'),''),COALESCE(to_char(s.end_time,'HH24:MI'),''),s.is_off,s.version FROM attendance_shifts s JOIN users u ON u.id=s.employee_id WHERE s.work_date >= $1::date AND s.work_date < $2::date`
	args := []any{m + "-01", end}
	if branch != "" {
		query += ` AND s.branch_id=$3`
		args = append(args, branch)
	}
	query += ` ORDER BY s.work_date,u.name LIMIT 2000`
	rows, err := a.DB.QueryContext(c, query, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var x attendanceShift
		if rows.Scan(&x.ID, &x.EmployeeID, &x.EmployeeName, &x.WorkDate, &x.BranchID, &x.Start, &x.End, &x.Off, &x.Version) != nil {
			fail(c, 500, "Gagal membaca shift.")
			return
		}
		items = append(items, gin.H{"id": x.ID, "employeeId": x.EmployeeID, "employeeName": x.EmployeeName, "workDate": x.WorkDate, "branchId": x.BranchID, "start": x.Start, "end": x.End, "off": x.Off, "version": x.Version})
	}
	if rows.Err() != nil {
		fail(c, 500, "Gagal membaca shift.")
		return
	}
	ok(c, gin.H{"items": items})
}

func attendanceSaveShift(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		EmployeeID string `json:"employeeId"`
		WorkDate   string `json:"workDate"`
		BranchID   string `json:"branchId"`
		Start      string `json:"start"`
		End        string `json:"end"`
		Off        bool   `json:"off"`
		Clear      bool   `json:"clear"`
		Version    int    `json:"version"`
	}
	if !bind(c, &p) {
		return
	}
	if !attendanceDate(p.WorkDate) || p.WorkDate < attendanceToday() || p.EmployeeID == "" || p.BranchID == "" || (!p.Clear && !p.Off && (!attendanceTime(p.Start) || !attendanceTime(p.End) || p.End == p.Start)) {
		fail(c, 400, "Data shift tidak valid atau tanggal sudah lewat.")
		return
	}
	var exists bool
	effExpr := effectiveBranchExpr("d", "$3")
	err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM users u JOIN employee_directory d ON d.linked_user_id=u.id WHERE u.id=$1 AND u.status='Active' AND NOT u.system_managed AND d.employment_status='Active' AND d.deleted_at IS NULL AND `+effExpr+`=$2 AND (d.join_date IS NULL OR d.join_date <= $3::date) AND (d.resignation_date IS NULL OR d.resignation_date > $3::date)) AND EXISTS(SELECT 1 FROM branches WHERE id=$2 AND status='Active' AND schedule_type='monthly')`, p.EmployeeID, p.BranchID, p.WorkDate).Scan(&exists)
	if err != nil {
		writeError(c, err)
		return
	}
	if !exists {
		fail(c, 400, "Karyawan tidak aktif atau cabang bukan Monthly Schedule.")
		return
	}
	var start, end any
	if !p.Off {
		start = p.Start
		end = p.End
	}
	var id string
	var version int
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	monthStart := p.WorkDate[:7] + "-01"
	_, err = tx.ExecContext(c, `INSERT INTO attendance_shift_periods(id,branch_id,month_start,created_by) VALUES($1,$2,$3,$4) ON CONFLICT(branch_id,month_start) DO NOTHING`, ksuid.New().String(), p.BranchID, monthStart, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	var periodStatus string
	err = tx.QueryRowContext(c, `SELECT status FROM attendance_shift_periods WHERE branch_id=$1 AND month_start=$2 FOR UPDATE`, p.BranchID, monthStart).Scan(&periodStatus)
	if err != nil {
		writeError(c, err)
		return
	}
	if periodStatus != "Draft" && periodStatus != "Published" {
		fail(c, 409, "Status periode tidak valid.")
		return
	}
	if p.Clear {
		err = tx.QueryRowContext(c, `DELETE FROM attendance_shifts WHERE employee_id=$1 AND work_date=$2 AND branch_id=$3 AND source<>'fixed' AND version=$4 RETURNING id`, p.EmployeeID, p.WorkDate, p.BranchID, p.Version).Scan(&id)
		if err == sql.ErrNoRows {
			fail(c, 409, "Shift telah berubah atau belum ada draft. Muat ulang halaman.")
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `UPDATE attendance_shift_periods SET version=version+1,updated_at=now() WHERE branch_id=$1 AND month_start=$2::date`, p.BranchID, monthStart); err != nil {
			writeError(c, err)
			return
		}
		var employeeName string
		_ = tx.QueryRowContext(c, `SELECT name FROM users WHERE id=$1`, p.EmployeeID).Scan(&employeeName)
		_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shift_cleared','attendance','attendance_shift',$3,$4)`, ksuid.New().String(), u.ID, id, auditDisplaySummary(u.Name, "attendance.shift_cleared", "attendance_shift", id, p.WorkDate+" untuk "+employeeName+" dikosongkan ke Not assigned", nil, nil))
		if err != nil {
			writeError(c, err)
			return
		}
		if err = tx.Commit(); err != nil {
			writeError(c, err)
			return
		}
		ok(c, gin.H{"id": id, "cleared": true})
		return
	}
	err = tx.QueryRowContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(employee_id,work_date) DO UPDATE SET start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,updated_by=EXCLUDED.updated_by,updated_at=now(),version=attendance_shifts.version+1 WHERE attendance_shifts.version=$9 AND attendance_shifts.branch_id=EXCLUDED.branch_id RETURNING id,version`, ksuid.New().String(), p.EmployeeID, p.WorkDate, p.BranchID, start, end, p.Off, u.ID, p.Version).Scan(&id, &version)
	if err == sql.ErrNoRows {
		fail(c, 409, "Shift telah berubah. Muat ulang halaman.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE attendance_shift_periods SET version=version+1,updated_at=now() WHERE branch_id=$1 AND month_start=$2::date`, p.BranchID, monthStart); err != nil {
		writeError(c, err)
		return
	}
	var employeeName string
	_ = tx.QueryRowContext(c, `SELECT name FROM users WHERE id=$1`, p.EmployeeID).Scan(&employeeName)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shift_saved','attendance','attendance_shift',$3,$4)`, ksuid.New().String(), u.ID, id, auditDisplaySummary(u.Name, "attendance.shift_saved", "attendance_shift", id, p.WorkDate+" untuk "+employeeName, nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "version": version})
}

func attendanceLocations(c *gin.Context, a *auth.Service) {
	items := []gin.H{}
	rows, err := a.DB.QueryContext(c, `SELECT b.id,b.name,l.latitude,l.longitude,l.radius_m,l.updated_at FROM attendance_locations l JOIN branches b ON b.id=l.branch_id ORDER BY b.name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var lat, lon float64
		var radius int
		var at time.Time
		if rows.Scan(&id, &name, &lat, &lon, &radius, &at) != nil {
			fail(c, 500, "Gagal membaca lokasi.")
			return
		}
		items = append(items, gin.H{"branchId": id, "branchName": name, "latitude": lat, "longitude": lon, "radiusM": radius, "updatedAt": at})
	}
	ok(c, gin.H{"items": items})
}
func attendanceLocationQR(c *gin.Context, a *auth.Service) {
	var token string
	err := a.DB.QueryRowContext(c, `SELECT qr_token FROM attendance_locations WHERE branch_id=$1`, c.Param("branch")).Scan(&token)
	if err == sql.ErrNoRows {
		fail(c, 404, "QR cabang belum tersedia.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"branchId": c.Param("branch"), "qrValue": "WMATT:" + c.Param("branch") + ":" + token})
}
func attendanceSaveLocation(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		RadiusM   int     `json:"radiusM"`
	}
	if !bind(c, &p) {
		return
	}
	if math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) || math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180 || p.RadiusM < 20 || p.RadiusM > 2000 {
		fail(c, 400, "Koordinat atau radius tidak valid.")
		return
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		fail(c, 500, "Gagal membuat QR.")
		return
	}
	secret := base64.RawURLEncoding.EncodeToString(token)
	var active bool
	err := a.DB.QueryRowContext(c, `SELECT status='Active' FROM branches WHERE id=$1`, c.Param("branch")).Scan(&active)
	if err == sql.ErrNoRows || !active {
		fail(c, 400, "Cabang tidak aktif.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	err = a.DB.QueryRowContext(c, `INSERT INTO attendance_locations(branch_id,latitude,longitude,radius_m,qr_token,updated_by) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(branch_id) DO UPDATE SET latitude=$2,longitude=$3,radius_m=$4,updated_by=$6,updated_at=now() RETURNING qr_token`, c.Param("branch"), p.Latitude, p.Longitude, p.RadiusM, secret, u.ID).Scan(&secret)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"branchId": c.Param("branch"), "qrToken": secret, "qrValue": "WMATT:" + c.Param("branch") + ":" + secret})
}

func distanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	toRad := math.Pi / 180
	dlat := (lat2 - lat1) * toRad
	dlon := (lon2 - lon1) * toRad
	a := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * r * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
type clockPayload struct {
	Type       string  `json:"type"`
	QRValue    string  `json:"qrValue"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
	AccuracyM  float64 `json:"accuracyM"`
	RequestKey string  `json:"requestKey"`
}

type clockValidationResult struct {
	BranchID      string
	BranchName    string
	WorkDate      string
	ShiftStart    string
	ShiftEnd      string
	DistanceM     float64
	RadiusM       int
	LocationValid bool
	ClockInAt     *time.Time
	Now           time.Time
}

func isWithinOvernightCutoff(today, todayShiftStart string, todayOff bool, now time.Time) bool {
	if todayOff || todayShiftStart == "" {
		return true
	}
	cutoff, err := time.ParseInLocation("2006-01-02 15:04", today+" "+todayShiftStart, attendanceZone())
	if err != nil {
		return false
	}
	return now.In(attendanceZone()).Before(cutoff)
}

func resolveClockWorkDate(c *gin.Context, db *sql.DB, employeeID, eventType string, now time.Time) (string, error) {
	todayTime := now.In(attendanceZone())
	today := todayTime.Format("2006-01-02")
	yesterday := todayTime.AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := todayTime.AddDate(0, 0, 1).Format("2006-01-02")
	if err := materializeFixedShifts(c, db, yesterday, tomorrow, employeeID); err != nil {
		return "", err
	}
	if eventType != "OUT" {
		return today, nil
	}
	var yStart, yEnd string
	var yOff bool
	err := db.QueryRowContext(c, `SELECT COALESCE(to_char(start_time,'HH24:MI'),''),COALESCE(to_char(end_time,'HH24:MI'),''),is_off FROM attendance_effective_shifts WHERE employee_id=$1 AND work_date=$2`, employeeID, yesterday).Scan(&yStart, &yEnd, &yOff)
	if err != nil || yOff || yStart == "" || yEnd == "" || yEnd >= yStart {
		return today, nil
	}
	var yPrev string
	_ = db.QueryRowContext(c, `SELECT event_type FROM attendance_events WHERE employee_id=$1 AND work_date=$2 ORDER BY occurred_at DESC LIMIT 1`, employeeID, yesterday).Scan(&yPrev)
	if yPrev != "IN" {
		return today, nil
	}
	var tStart string
	var tOff bool
	err = db.QueryRowContext(c, `SELECT COALESCE(to_char(start_time,'HH24:MI'),''),is_off FROM attendance_effective_shifts WHERE employee_id=$1 AND work_date=$2`, employeeID, today).Scan(&tStart, &tOff)
	if err == sql.ErrNoRows {
		tOff = true
	} else if err != nil {
		return "", err
	}
	if isWithinOvernightCutoff(today, tStart, tOff, todayTime) {
		return yesterday, nil
	}
	return today, nil
}

func validateClockRequest(c *gin.Context, a *auth.Service, u auth.User, p clockPayload) (*clockValidationResult, bool) {
	if u.Status != "Active" {
		fail(c, 403, "Akun tidak aktif.")
		return nil, false
	}
	if p.Type != "IN" && p.Type != "OUT" || math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) || math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180 || math.IsNaN(p.AccuracyM) || p.AccuracyM < 0 || p.AccuracyM > 100 {
		fail(c, 400, "Data presensi atau akurasi lokasi tidak valid.")
		return nil, false
	}
	parts := strings.Split(p.QRValue, ":")
	if len(parts) != 3 || parts[0] != "WMATT" {
		fail(c, 400, "QR tidak valid.")
		return nil, false
	}
	var lat, lon float64
	var radius int
	var token, qrBranchName string
	err := a.DB.QueryRowContext(c, `SELECT l.latitude,l.longitude,l.radius_m,l.qr_token,b.name FROM attendance_locations l JOIN branches b ON b.id=l.branch_id WHERE l.branch_id=$1`, parts[1]).Scan(&lat, &lon, &radius, &token, &qrBranchName)
	if err == sql.ErrNoRows || token != parts[2] {
		fail(c, 400, "QR tidak valid atau telah diganti.")
		return nil, false
	}
	if err != nil {
		writeError(c, err)
		return nil, false
	}
	distance := distanceMeters(lat, lon, p.Latitude, p.Longitude)
	locationValid := distance+p.AccuracyM <= float64(radius)
	now := time.Now().In(attendanceZone())
	workDate, err := resolveClockWorkDate(c, a.DB, u.ID, p.Type, now)
	if err != nil {
		writeError(c, err)
		return nil, false
	}
	var branch, shiftStart, shiftEnd string
	var off bool
	err = a.DB.QueryRowContext(c, `SELECT s.branch_id,COALESCE(to_char(s.start_time,'HH24:MI'),''),COALESCE(to_char(s.end_time,'HH24:MI'),''),s.is_off FROM attendance_effective_shifts s JOIN branches b ON b.id=s.branch_id WHERE s.employee_id=$1 AND s.work_date=$2`, u.ID, workDate).Scan(&branch, &shiftStart, &shiftEnd, &off)
	if err == sql.ErrNoRows {
		fail(c, 422, "Jadwal hari ini belum tersedia.")
		return nil, false
	}
	if err != nil {
		writeError(c, err)
		return nil, false
	}
	if off || branch != parts[1] {
		fail(c, 422, "QR tidak sesuai dengan jadwal cabang hari ini.")
		return nil, false
	}
	var previous string
	var prevAt time.Time
	_ = a.DB.QueryRowContext(c, `SELECT event_type,occurred_at FROM attendance_events WHERE employee_id=$1 AND work_date=$2 ORDER BY occurred_at DESC LIMIT 1`, u.ID, workDate).Scan(&previous, &prevAt)
	if p.Type == "OUT" && previous == "" {
		fail(c, 422, "Belum ada Clock In yang valid untuk sesi ini. Ajukan melalui Attendance Request.")
		return nil, false
	}
	if p.Type == "OUT" && previous != "IN" {
		fail(c, 409, "Clock Out sudah tercatat untuk sesi ini.")
		return nil, false
	}
	if p.Type == "IN" && previous != "" {
		fail(c, 409, "Urutan presensi tidak valid atau sudah tercatat.")
		return nil, false
	}
	var clockInAt *time.Time
	if p.Type == "OUT" && previous == "IN" {
		t := prevAt
		clockInAt = &t
	}
	return &clockValidationResult{
		BranchID:      branch,
		BranchName:    qrBranchName,
		WorkDate:      workDate,
		ShiftStart:    shiftStart,
		ShiftEnd:      shiftEnd,
		DistanceM:     distance,
		RadiusM:       radius,
		LocationValid: locationValid,
		ClockInAt:     clockInAt,
		Now:           now,
	}, true
}

func attendanceClockPreview(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p clockPayload
	if !bind(c, &p) {
		return
	}
	res, valid := validateClockRequest(c, a, u, p)
	if !valid {
		return
	}
	msg := "Lokasi terverifikasi di dalam radius cabang."
	if !res.LocationValid {
		msg = "Lokasi berada di luar radius cabang atau akurasi GPS terlalu rendah."
	}
	ok(c, gin.H{
		"branchId":      res.BranchID,
		"branchName":    res.BranchName,
		"workDate":      res.WorkDate,
		"shiftStart":    res.ShiftStart,
		"shiftEnd":      res.ShiftEnd,
		"distanceM":     int(math.Round(res.DistanceM)),
		"accuracyM":     int(math.Round(p.AccuracyM)),
		"radiusM":       res.RadiusM,
		"locationValid": res.LocationValid,
		"eligible":      res.LocationValid,
		"clockInAt":     res.ClockInAt,
		"message":       msg,
	})
}

func attendanceClock(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p clockPayload
	if !bind(c, &p) {
		return
	}
	if len(p.RequestKey) < 8 || len(p.RequestKey) > 100 {
		fail(c, 400, "Kunci permintaan presensi tidak valid.")
		return
	}
	var existingID, existingType, existingDate, existingBranch string
	var existingAt time.Time
	err := a.DB.QueryRowContext(c, `SELECT id,event_type,work_date::text,branch_id,occurred_at FROM attendance_events WHERE employee_id=$1 AND request_key=$2`, u.ID, p.RequestKey).Scan(&existingID, &existingType, &existingDate, &existingBranch, &existingAt)
	if err == nil {
		if existingType != p.Type {
			fail(c, 409, "Kunci permintaan sudah dipakai untuk presensi lain.")
			return
		}
		ok(c, gin.H{"id": existingID, "workDate": existingDate, "type": p.Type, "branchId": existingBranch, "occurredAt": existingAt})
		return
	}
	if err != sql.ErrNoRows {
		writeError(c, err)
		return
	}
	res, valid := validateClockRequest(c, a, u, p)
	if !valid {
		return
	}
	if !res.LocationValid {
		fail(c, 422, "Lokasi berada di luar radius cabang atau akurasi GPS terlalu rendah.")
		return
	}
	id := ksuid.New().String()
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var occurredAt time.Time
	err = tx.QueryRowContext(c, `INSERT INTO attendance_events(id,employee_id,work_date,event_type,branch_id,distance_m,accuracy_m,request_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING id,occurred_at`, id, u.ID, res.WorkDate, p.Type, res.BranchID, int(math.Round(res.DistanceM)), p.AccuracyM, p.RequestKey).Scan(&id, &occurredAt)
	if err == sql.ErrNoRows {
		fail(c, 409, "Presensi sudah tercatat. Muat ulang halaman.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if p.Type == "OUT" && res.ClockInAt != nil && occurredAt.Before(*res.ClockInAt) {
		fail(c, 422, "Waktu Clock Out tidak boleh lebih awal dari Clock In.")
		return
	}
	late := p.Type == "IN" && isClockInLate(res.WorkDate, res.ShiftStart, occurredAt)
	earlyOut := p.Type == "OUT" && isClockOutEarly(res.WorkDate, res.ShiftStart, res.ShiftEnd, occurredAt)
	auditAction := "attendance.clock_in"
	resultLabel := "on_time"
	if late {
		resultLabel = "late"
	}
	if p.Type == "OUT" {
		auditAction = "attendance.clock_out"
		resultLabel = "complete"
		if earlyOut {
			resultLabel = "early_out"
		}
	}
	after, _ := json.Marshal(gin.H{
		"type":      p.Type,
		"workDate":  res.WorkDate,
		"branchId":  res.BranchID,
		"distanceM": int(math.Round(res.DistanceM)),
		"accuracyM": p.AccuracyM,
		"late":      late,
		"earlyOut":  earlyOut,
		"result":    resultLabel,
	})
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,$3,'attendance','attendance_event',$4,$5,$6)`, ksuid.New().String(), u.ID, auditAction, id, after, auditDisplaySummary(u.Name, auditAction, "attendance_event", id, res.WorkDate+" · "+res.BranchName+" · "+resultLabel, nil, nil)); err != nil {
		writeError(c, err)
		return
	}
	awarded := 0
	if p.Type == "IN" {
		awarded, err = awardAttendanceStreaks(c, tx, u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	if awarded > 0 {
		broadcastNotification()
	}
	ok(c, gin.H{
		"id":         id,
		"workDate":   res.WorkDate,
		"type":       p.Type,
		"branchId":   res.BranchID,
		"branchName": res.BranchName,
		"occurredAt": occurredAt,
		"late":       late,
		"earlyOut":   earlyOut,
	})
}

func attendanceCreateCorrection(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if u.Status != "Active" {
		fail(c, 403, "Akun tidak aktif.")
		return
	}
	var p struct {
		WorkDate      string `json:"workDate"`
		Type          string `json:"type"`
		RequestedTime string `json:"requestedTime"`
		Reason        string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	nowWIB := time.Now().In(attendanceZone())
	today := nowWIB.Format("2006-01-02")
	currentHHMM := nowWIB.Format("15:04")
	if !attendanceDate(p.WorkDate) || p.WorkDate > today || p.Type != "IN" && p.Type != "OUT" || !attendanceTime(p.RequestedTime) || len(p.Reason) < 10 || len(p.Reason) > 1000 {
		fail(c, 400, "Data koreksi tidak valid.")
		return
	}
	if p.WorkDate == today && p.RequestedTime > currentHHMM {
		fail(c, 400, "Jam presensi tidak boleh melewati waktu sekarang.")
		return
	}
	workDay, _ := time.Parse("2006-01-02", p.WorkDate)
	if err := materializeFixedShifts(c, a.DB, p.WorkDate, workDay.AddDate(0, 0, 1).Format("2006-01-02"), u.ID); err != nil {
		writeError(c, err)
		return
	}
	var hasShift bool
	err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_effective_shifts s WHERE s.employee_id=$1 AND s.work_date=$2 AND NOT s.is_off)`, u.ID, p.WorkDate).Scan(&hasShift)
	if err != nil {
		writeError(c, err)
		return
	}
	if !hasShift {
		fail(c, 422, "Tidak ada shift kerja pada tanggal tersebut.")
		return
	}
	var duplicate bool
	err = a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_corrections WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 AND status IN ('Pending','Approved'))`, u.ID, p.WorkDate, p.Type).Scan(&duplicate)
	if err != nil {
		writeError(c, err)
		return
	}
	if duplicate {
		fail(c, 409, "Koreksi untuk jenis ini sudah diajukan atau disetujui.")
		return
	}
	oppositeType := "OUT"
	if p.Type == "OUT" {
		oppositeType = "IN"
	}
	var oppositeTime string
	_ = a.DB.QueryRowContext(c, `SELECT COALESCE((SELECT to_char(occurred_at AT TIME ZONE 'Asia/Jakarta','HH24:MI') FROM attendance_events WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 LIMIT 1),(SELECT to_char(requested_time,'HH24:MI') FROM attendance_corrections WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 AND status='Approved' LIMIT 1),'')`, u.ID, p.WorkDate, oppositeType).Scan(&oppositeTime)
	if oppositeTime != "" {
		if p.Type == "OUT" && p.RequestedTime <= oppositeTime {
			fail(c, 400, "Jam Clock Out harus setelah Clock In.")
			return
		}
		if p.Type == "IN" && p.RequestedTime >= oppositeTime {
			fail(c, 400, "Jam Clock In harus sebelum Clock Out.")
			return
		}
	}
	id := ksuid.New().String()
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(c, `INSERT INTO attendance_corrections(id,employee_id,work_date,event_type,requested_time,reason) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, id, u.ID, p.WorkDate, p.Type, p.RequestedTime, p.Reason)
	if err != nil {
		writeError(c, err)
		return
	}
	var inserted bool
	if err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_corrections WHERE id=$1)`, id).Scan(&inserted); err != nil {
		writeError(c, err)
		return
	}
	if !inserted {
		fail(c, 409, "Koreksi serupa sudah diajukan.")
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'Requested',NULL,'Pending',$4)`, ksuid.New().String(), id, u.ID, p.Reason)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||usr.id),usr.id,'attendance_review','Koreksi presensi menunggu review',$2,'/attendance' FROM users usr
 JOIN user_roles ur ON ur.user_id=usr.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions perm ON perm.id=rp.permission_id
 WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='attendance.review' GROUP BY usr.id ON CONFLICT DO NOTHING`, id, u.Name+" mengajukan koreksi "+p.Type+" untuk presensi tanggal "+p.WorkDate+". Mohon ditinjau.", u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.correction_requested','attendance','attendance_correction',$3,$4)`, ksuid.New().String(), u.ID, id, auditDisplaySummary(u.Name, "attendance.correction_requested", "attendance_correction", id, p.Type+" tanggal "+p.WorkDate, nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": "Pending"})
}

func attendanceCreateCorrectionsBatch(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if u.Status != "Active" {
		fail(c, 403, "Akun tidak aktif.")
		return
	}
	var p struct {
		WorkDate string `json:"workDate"`
		Reason   string `json:"reason"`
		Entries  []struct {
			Type          string `json:"type"`
			RequestedTime string `json:"requestedTime"`
		} `json:"entries"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	nowWIB := time.Now().In(attendanceZone())
	today := nowWIB.Format("2006-01-02")
	currentHHMM := nowWIB.Format("15:04")
	if !attendanceDate(p.WorkDate) || p.WorkDate > today || len(p.Reason) < 10 || len(p.Reason) > 1000 || len(p.Entries) != 2 || p.Entries[0].Type != "IN" || p.Entries[1].Type != "OUT" || !attendanceTime(p.Entries[0].RequestedTime) || !attendanceTime(p.Entries[1].RequestedTime) || p.Entries[1].RequestedTime <= p.Entries[0].RequestedTime {
		fail(c, 400, "Data koreksi Clock In dan Clock Out tidak valid.")
		return
	}
	if p.WorkDate == today && (p.Entries[0].RequestedTime > currentHHMM || p.Entries[1].RequestedTime > currentHHMM) {
		fail(c, 400, "Jam presensi tidak boleh melewati waktu sekarang.")
		return
	}
	workDay, _ := time.Parse("2006-01-02", p.WorkDate)
	if err := materializeFixedShifts(c, a.DB, p.WorkDate, workDay.AddDate(0, 0, 1).Format("2006-01-02"), u.ID); err != nil {
		writeError(c, err)
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var hasShift bool
	err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_effective_shifts s WHERE s.employee_id=$1 AND s.work_date=$2 AND NOT s.is_off)`, u.ID, p.WorkDate).Scan(&hasShift)
	if err != nil {
		writeError(c, err)
		return
	}
	if !hasShift {
		fail(c, 422, "Tidak ada shift kerja pada tanggal tersebut.")
		return
	}
	for _, entry := range p.Entries {
		var duplicate bool
		err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_corrections WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 AND status IN ('Pending','Approved'))`, u.ID, p.WorkDate, entry.Type).Scan(&duplicate)
		if err != nil {
			writeError(c, err)
			return
		}
		if duplicate {
			fail(c, 409, "Koreksi untuk Clock In/Out sudah diajukan atau disetujui.")
			return
		}
	}
	ids := make([]string, 0, 2)
	for _, entry := range p.Entries {
		id := ksuid.New().String()
		_, err = tx.ExecContext(c, `INSERT INTO attendance_corrections(id,employee_id,work_date,event_type,requested_time,reason) VALUES($1,$2,$3,$4,$5,$6)`, id, u.ID, p.WorkDate, entry.Type, entry.RequestedTime, p.Reason)
		if err != nil {
			writeError(c, err)
			return
		}
		_, err = tx.ExecContext(c, `INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'Requested',NULL,'Pending',$4)`, ksuid.New().String(), id, u.ID, p.Reason)
		if err != nil {
			writeError(c, err)
			return
		}
		_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) SELECT md5($1||usr.id),usr.id,'attendance_review','Koreksi presensi menunggu review',$2,'/attendance' FROM users usr JOIN user_roles ur ON ur.user_id=usr.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions perm ON perm.id=rp.permission_id WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='attendance.review' GROUP BY usr.id ON CONFLICT DO NOTHING`, id, u.Name+" mengajukan koreksi "+entry.Type+" untuk presensi tanggal "+p.WorkDate+". Mohon ditinjau.", u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.correction_requested','attendance','attendance_correction',$3,$4)`, ksuid.New().String(), u.ID, id, auditDisplaySummary(u.Name, "attendance.correction_requested", "attendance_correction", id, entry.Type+" tanggal "+p.WorkDate, nil, nil))
		if err != nil {
			writeError(c, err)
			return
		}
		ids = append(ids, id)
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"items": []gin.H{{"id": ids[0], "type": "IN", "status": "Pending"}, {"id": ids[1], "type": "OUT", "status": "Pending"}}})
}
func attendanceDecision(c *gin.Context, a *auth.Service) {
	reviewer, _ := current(c)
	hr, admin := attendanceRoles(reviewer)
	if !hr || admin {
		fail(c, 403, "Persetujuan presensi hanya tersedia untuk HR.")
		return
	}
	var p struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
		Version  int    `json:"version"`
	}
	if !bind(c, &p) {
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	if p.Decision != "Approved" && p.Decision != "Rejected" || len(p.Note) < 5 || len(p.Note) > 1000 {
		fail(c, 400, "Keputusan atau catatan tidak valid.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var ownerID, workDate, eventType string
	err = tx.QueryRowContext(c, `UPDATE attendance_corrections SET status=$1,reviewer_id=$2,review_note=$3,reviewed_at=now(),version=version+1 WHERE id=$4 AND status='Pending' AND version=$5 AND employee_id<>$2 RETURNING employee_id,work_date::text,event_type`, p.Decision, reviewer.ID, p.Note, c.Param("id"), p.Version).Scan(&ownerID, &workDate, &eventType)
	if err == sql.ErrNoRows {
		fail(c, http.StatusConflict, "Koreksi berubah, tidak ditemukan, atau tidak boleh direview sendiri.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,'Pending',$4,$5)`, ksuid.New().String(), c.Param("id"), reviewer.ID, p.Decision, p.Note)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'attendance_decision','Koreksi presensi diputuskan',$3,'/attendance')`, ksuid.New().String(), ownerID, "Koreksi "+eventType+" tanggal "+workDate+" "+p.Decision+" oleh "+reviewer.Name+". Catatan: "+p.Note)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.correction_decided','attendance','attendance_correction',$3,$4)`, ksuid.New().String(), reviewer.ID, c.Param("id"), auditDisplaySummary(reviewer.Name, "attendance.correction_decided", "attendance_correction", c.Param("id"), eventType+" tanggal "+workDate+" "+p.Decision, nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if p.Decision == "Approved" && eventType == "IN" {
		if _, err = awardAttendanceStreaks(c, tx, ownerID); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"status": p.Decision})
}

func attendanceCancelCorrection(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if u.Status != "Active" {
		fail(c, 403, "Akun tidak aktif.")
		return
	}
	var p struct {
		Version int    `json:"version"`
		Note    string `json:"note"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Version < 1 {
		fail(c, 400, "Versi pengajuan tidak valid.")
		return
	}
	note := strings.TrimSpace(p.Note)
	if note == "" {
		note = "Dibatalkan oleh pemohon."
	}
	if len(note) > 1000 {
		fail(c, 400, "Catatan pembatalan terlalu panjang.")
		return
	}
	id := c.Param("id")
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	var ownerID, currentStatus string
	err = tx.QueryRowContext(c, `SELECT employee_id,status FROM attendance_corrections WHERE id=$1 FOR UPDATE`, id).Scan(&ownerID, &currentStatus)
	if err == sql.ErrNoRows {
		fail(c, 404, "Pengajuan koreksi tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if ownerID != u.ID {
		fail(c, 403, "Anda tidak memiliki izin untuk membatalkan pengajuan ini.")
		return
	}
	if currentStatus != "Pending" {
		fail(c, http.StatusConflict, "Pengajuan sudah berstatus "+currentStatus+" dan tidak dapat dibatalkan.")
		return
	}

	var workDate, eventType string
	err = tx.QueryRowContext(c, `UPDATE attendance_corrections SET status='Cancelled',version=version+1 WHERE id=$1 AND employee_id=$2 AND status='Pending' AND version=$3 RETURNING work_date::text,event_type`, id, u.ID, p.Version).Scan(&workDate, &eventType)
	if err == sql.ErrNoRows {
		fail(c, http.StatusConflict, "Pengajuan telah berubah atau diproses. Muat ulang halaman.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}

	_, err = tx.ExecContext(c, `INSERT INTO attendance_correction_events(id,correction_id,actor_id,action,from_status,to_status,note) VALUES(md5($1||':cancelled'),$1,$2,'Cancelled','Pending','Cancelled',$3) ON CONFLICT DO NOTHING`, id, u.ID, note)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||':cancel:'||usr.id),usr.id,'attendance_review','Koreksi presensi dibatalkan',$2,'/attendance' FROM users usr
 JOIN user_roles ur ON ur.user_id=usr.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions perm ON perm.id=rp.permission_id
 WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='attendance.review' GROUP BY usr.id ON CONFLICT DO NOTHING`, id, u.Name+" membatalkan koreksi "+eventType+" untuk tanggal "+workDate+".", u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES(md5($1||':cancel_audit'),$2,'attendance.correction_cancelled','attendance','attendance_correction',$1,$3) ON CONFLICT DO NOTHING`, id, u.ID, auditDisplaySummary(u.Name, "attendance.correction_cancelled", "attendance_correction", id, eventType+" tanggal "+workDate+" Cancelled", nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": "Cancelled"})
}
