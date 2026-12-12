package routes

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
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
	r.GET("/attendance/employees", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceEmployees(c, a) })
	r.GET("/attendance/me", attendanceAccess(a, "attendance.read_own", false), func(c *gin.Context) { attendanceMe(c, a) })
	r.GET("/attendance/shifts", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceShifts(c, a) })
	r.PUT("/attendance/shifts", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceSaveShift(c, a) })
	r.POST("/attendance/shifts/import", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceImportShifts(c, a) })
	r.GET("/attendance/locations", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceLocations(c, a) })
	r.GET("/attendance/locations/:branch/qr", attendanceAccess(a, "attendance.qr.view", true), func(c *gin.Context) { attendanceLocationQR(c, a) })
	r.POST("/attendance/corrections/batch", attendanceAccess(a, "attendance.correct", false), func(c *gin.Context) { attendanceCreateCorrectionsBatch(c, a) })
	r.PUT("/attendance/locations/:branch", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendanceSaveLocation(c, a) })
	r.POST("/attendance/clock", attendanceAccess(a, "attendance.clock", false), func(c *gin.Context) { attendanceClock(c, a) })
	r.GET("/attendance/corrections", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceCorrections(c, a, true) })
	r.POST("/attendance/corrections", attendanceAccess(a, "attendance.correct", false), func(c *gin.Context) { attendanceCreateCorrection(c, a) })
	r.POST("/attendance/corrections/:id/decision", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceDecision(c, a) })
	r.GET("/attendance/corrections/:id/events", func(c *gin.Context) { attendanceCorrectionHistory(c, a) })
	r.GET("/attendance/report", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceReport(c, a) })
	r.GET("/attendance/logs", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendanceLogs(c, a) })
	r.GET("/attendance/periods", attendanceAccess(a, "attendance.review", true), func(c *gin.Context) { attendancePeriods(c, a) })
	r.POST("/attendance/periods/:id/publish", attendanceAccess(a, "attendance.manage", true), func(c *gin.Context) { attendancePublishPeriod(c, a) })
}

func attendanceEmployees(c *gin.Context, a *auth.Service) {
	items := []gin.H{}
	rows, err := a.DB.QueryContext(c, `SELECT u.id,d.full_name,COALESCE(d.branch_id, ''),COALESCE(d.join_date::text, '') FROM employee_directory d JOIN users u ON u.id=d.linked_user_id WHERE u.status='Active' AND d.employment_status='Active' AND d.deleted_at IS NULL AND NOT u.system_managed ORDER BY d.full_name LIMIT 1000`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, branchID, joinDate string
		if rows.Scan(&id, &name, &branchID, &joinDate) != nil {
			fail(c, 500, "Gagal membaca karyawan.")
			return
		}
		items = append(items, gin.H{"id": id, "name": name, "branchId": branchID, "joinDate": joinDate})
	}
	if rows.Err() != nil {
		fail(c, 500, "Gagal membaca karyawan.")
		return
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
func attendanceToday() string { return time.Now().In(attendanceZone()).Format("2006-01-02") }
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
	rows, err := a.DB.QueryContext(c, `SELECT s.id,s.work_date::text,s.branch_id,b.name,COALESCE(to_char(s.start_time,'HH24:MI'),''),COALESCE(to_char(s.end_time,'HH24:MI'),''),s.is_off,s.version,COALESCE(l.radius_m,0) FROM attendance_shifts s JOIN branches b ON b.id=s.branch_id LEFT JOIN attendance_locations l ON l.branch_id=s.branch_id LEFT JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date WHERE (p.status='Published' OR s.source='fixed') AND s.employee_id=$1 AND s.work_date >= $2::date AND s.work_date < $3::date ORDER BY s.work_date`, u.ID, m+"-01", end)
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
		events = append(events, gin.H{"id": id, "workDate": date, "type": typ, "at": at, "branchId": branch, "distanceM": distance})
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
	query := `SELECT x.id,x.employee_id,usr.name,x.work_date::text,x.event_type,to_char(x.requested_time,'HH24:MI'),x.reason,x.status,x.version,COALESCE(x.review_note,''),x.created_at FROM attendance_corrections x JOIN users usr ON usr.id=x.employee_id `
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
		var id, employee, name, date, typ, requested, reason, status, note string
		var version int
		var created time.Time
		if rows.Scan(&id, &employee, &name, &date, &typ, &requested, &reason, &status, &version, &note, &created) != nil {
			fail(c, 500, "Gagal membaca koreksi.")
			return
		}
		items = append(items, gin.H{"id": id, "employeeId": employee, "employeeName": name, "workDate": date, "type": typ, "requestedTime": requested, "reason": reason, "status": status, "version": version, "reviewNote": note, "createdAt": created})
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
		Version    int    `json:"version"`
	}
	if !bind(c, &p) {
		return
	}
	if !attendanceDate(p.WorkDate) || p.WorkDate < attendanceToday() || p.EmployeeID == "" || p.BranchID == "" || (!p.Off && (!attendanceTime(p.Start) || !attendanceTime(p.End))) {
		fail(c, 400, "Data shift tidak valid atau tanggal sudah lewat.")
		return
	}
	var exists bool
	err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM users u JOIN employee_directory d ON d.linked_user_id=u.id WHERE u.id=$1 AND u.status='Active' AND NOT u.system_managed AND d.employment_status='Active' AND d.deleted_at IS NULL AND d.branch_id=$2 AND (d.join_date IS NULL OR d.join_date <= $3::date)) AND EXISTS(SELECT 1 FROM branches WHERE id=$2 AND status='Active' AND schedule_type='monthly')`, p.EmployeeID, p.BranchID, p.WorkDate).Scan(&exists)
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
	if periodStatus != "Draft" {
		fail(c, 409, "Jadwal bulan ini sudah dipublikasi.")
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
func attendanceClock(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if u.Status != "Active" {
		fail(c, 403, "Akun tidak aktif.")
		return
	}
	var p struct {
		Type       string  `json:"type"`
		QRValue    string  `json:"qrValue"`
		Latitude   float64 `json:"latitude"`
		Longitude  float64 `json:"longitude"`
		AccuracyM  float64 `json:"accuracyM"`
		RequestKey string  `json:"requestKey"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Type != "IN" && p.Type != "OUT" || len(p.RequestKey) < 8 || len(p.RequestKey) > 100 || math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) || math.Abs(p.Latitude) > 90 || math.Abs(p.Longitude) > 180 || math.IsNaN(p.AccuracyM) || p.AccuracyM < 0 || p.AccuracyM > 100 {
		fail(c, 400, "Data presensi atau akurasi lokasi tidak valid.")
		return
	}
	var existingID, existingType, existingDate string
	err := a.DB.QueryRowContext(c, `SELECT id,event_type,work_date::text FROM attendance_events WHERE employee_id=$1 AND request_key=$2`, u.ID, p.RequestKey).Scan(&existingID, &existingType, &existingDate)
	if err == nil {
		if existingType != p.Type {
			fail(c, 409, "Kunci permintaan sudah dipakai untuk presensi lain.")
			return
		}
		ok(c, gin.H{"id": existingID, "workDate": existingDate, "type": p.Type})
		return
	}
	if err != sql.ErrNoRows {
		writeError(c, err)
		return
	}
	parts := strings.Split(p.QRValue, ":")
	if len(parts) != 3 || parts[0] != "WMATT" {
		fail(c, 400, "QR tidak valid.")
		return
	}
	var lat, lon float64
	var radius int
	var token string
	err = a.DB.QueryRowContext(c, `SELECT latitude,longitude,radius_m,qr_token FROM attendance_locations WHERE branch_id=$1`, parts[1]).Scan(&lat, &lon, &radius, &token)
	if err == sql.ErrNoRows || token != parts[2] {
		fail(c, 400, "QR tidak valid atau telah diganti.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	distance := distanceMeters(lat, lon, p.Latitude, p.Longitude)
	if distance+p.AccuracyM > float64(radius) {
		fail(c, 422, "Lokasi berada di luar radius cabang atau akurasi GPS terlalu rendah.")
		return
	}
	today := attendanceToday()
	tomorrow, _ := time.Parse("2006-01-02", today)
	if err := materializeFixedShifts(c, a.DB, today, tomorrow.AddDate(0, 0, 1).Format("2006-01-02"), u.ID); err != nil {
		writeError(c, err)
		return
	}
	var branch string
	var off bool
	err = a.DB.QueryRowContext(c, `SELECT s.branch_id,s.is_off FROM attendance_shifts s JOIN branches b ON b.id=s.branch_id LEFT JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date WHERE (p.status='Published' OR s.source='fixed') AND s.employee_id=$1 AND s.work_date=$2`, u.ID, today).Scan(&branch, &off)
	if err == sql.ErrNoRows {
		fail(c, 422, "Jadwal hari ini belum tersedia.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if off || branch != parts[1] {
		fail(c, 422, "QR tidak sesuai dengan jadwal cabang hari ini.")
		return
	}
	var previous string
	_ = a.DB.QueryRowContext(c, `SELECT event_type FROM attendance_events WHERE employee_id=$1 AND work_date=$2 ORDER BY occurred_at DESC LIMIT 1`, u.ID, today).Scan(&previous)
	if (p.Type == "IN" && previous != "") || (p.Type == "OUT" && previous != "IN") {
		fail(c, 409, "Urutan presensi tidak valid atau sudah tercatat.")
		return
	}
	id := ksuid.New().String()
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(c, `INSERT INTO attendance_events(id,employee_id,work_date,event_type,branch_id,distance_m,accuracy_m,request_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING id`, id, u.ID, today, p.Type, branch, int(math.Round(distance)), p.AccuracyM, p.RequestKey).Scan(&id)
	if err == sql.ErrNoRows {
		fail(c, 409, "Presensi sudah tercatat. Muat ulang halaman.")
		return
	}
	if err != nil {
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
	ok(c, gin.H{"id": id, "workDate": today, "type": p.Type})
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
	if !attendanceDate(p.WorkDate) || p.WorkDate > attendanceToday() || p.Type != "IN" && p.Type != "OUT" || !attendanceTime(p.RequestedTime) || len(p.Reason) < 10 || len(p.Reason) > 1000 {
		fail(c, 400, "Data koreksi tidak valid.")
		return
	}
	workDay, _ := time.Parse("2006-01-02", p.WorkDate)
	if err := materializeFixedShifts(c, a.DB, p.WorkDate, workDay.AddDate(0, 0, 1).Format("2006-01-02"), u.ID); err != nil {
		writeError(c, err)
		return
	}
	var hasShift bool
	err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_shifts s LEFT JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date WHERE (p.status='Published' OR s.source='fixed') AND s.employee_id=$1 AND s.work_date=$2 AND NOT s.is_off)`, u.ID, p.WorkDate).Scan(&hasShift)
	if err != nil {
		writeError(c, err)
		return
	}
	if !hasShift {
		fail(c, 422, "Tidak ada shift kerja pada tanggal tersebut.")
		return
	}
	var duplicate bool
	err = a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_events WHERE employee_id=$1 AND work_date=$2 AND event_type=$3) OR EXISTS(SELECT 1 FROM attendance_corrections WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 AND status IN ('Pending','Approved'))`, u.ID, p.WorkDate, p.Type).Scan(&duplicate)
	if err != nil {
		writeError(c, err)
		return
	}
	if duplicate {
		fail(c, 409, "Presensi atau koreksi untuk jenis ini sudah ada.")
		return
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
	if !attendanceDate(p.WorkDate) || p.WorkDate > attendanceToday() || len(p.Reason) < 10 || len(p.Reason) > 1000 || len(p.Entries) != 2 || p.Entries[0].Type != "IN" || p.Entries[1].Type != "OUT" || !attendanceTime(p.Entries[0].RequestedTime) || !attendanceTime(p.Entries[1].RequestedTime) || p.Entries[1].RequestedTime <= p.Entries[0].RequestedTime {
		fail(c, 400, "Data koreksi Clock In dan Clock Out tidak valid.")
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
	err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_shifts s LEFT JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date WHERE (p.status='Published' OR s.source='fixed') AND s.employee_id=$1 AND s.work_date=$2 AND NOT s.is_off)`, u.ID, p.WorkDate).Scan(&hasShift)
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
		err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_events WHERE employee_id=$1 AND work_date=$2 AND event_type=$3) OR EXISTS(SELECT 1 FROM attendance_corrections WHERE employee_id=$1 AND work_date=$2 AND event_type=$3 AND status IN ('Pending','Approved'))`, u.ID, p.WorkDate, entry.Type).Scan(&duplicate)
		if err != nil {
			writeError(c, err)
			return
		}
		if duplicate {
			fail(c, 409, "Presensi atau koreksi untuk Clock In/Out sudah ada.")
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
