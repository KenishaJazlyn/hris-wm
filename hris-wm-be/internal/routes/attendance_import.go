package routes

import (
	"database/sql"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

func attendanceImportShifts(c *gin.Context, a *auth.Service) {
	actor, _ := current(c)
	var p struct {
		BranchID string `json:"branchId"`
		Month    string `json:"month"`
		Entries  []struct {
			EmployeeID string `json:"employeeId"`
			WorkDate   string `json:"workDate"`
			Start      string `json:"start"`
			End        string `json:"end"`
			Off        bool   `json:"off"`
			Version    int    `json:"version"`
		} `json:"entries"`
	}
	if !bind(c, &p) {
		return
	}
	if p.BranchID == "" || !attendanceMonth(p.Month) || len(p.Entries) < 1 || len(p.Entries) > 31000 {
		fail(c, 400, "Cabang, bulan, atau jumlah baris tidak valid (maksimal 31.000).")
		return
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		key := e.EmployeeID + "|" + e.WorkDate
		if e.EmployeeID == "" || !attendanceDate(e.WorkDate) || e.WorkDate[:7] != p.Month || e.WorkDate < attendanceToday() || !e.Off && (!attendanceTime(e.Start) || !attendanceTime(e.End)) || seen[key] {
			fail(c, 400, "Baris import tidak valid, duplikat, atau tanggal sudah lewat.")
			return
		}
		seen[key] = true
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var active bool
	err = tx.QueryRowContext(c, `SELECT status='Active' AND schedule_type='monthly' FROM branches WHERE id=$1`, p.BranchID).Scan(&active)
	if err == sql.ErrNoRows || !active {
		fail(c, 400, "Cabang tidak aktif atau bukan Monthly Schedule.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	monthStart := p.Month + "-01"
	_, err = tx.ExecContext(c, `INSERT INTO attendance_shift_periods(id,branch_id,month_start,created_by) VALUES($1,$2,$3,$4) ON CONFLICT(branch_id,month_start) DO NOTHING`, ksuid.New().String(), p.BranchID, monthStart, actor.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	var status string
	err = tx.QueryRowContext(c, `SELECT status FROM attendance_shift_periods WHERE branch_id=$1 AND month_start=$2 FOR UPDATE`, p.BranchID, monthStart).Scan(&status)
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Draft" {
		fail(c, 409, "Periode sudah dipublikasi.")
		return
	}
	for _, e := range p.Entries {
		err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM users u JOIN employee_directory d ON d.linked_user_id=u.id WHERE u.id=$1 AND u.status='Active' AND NOT u.system_managed AND d.employment_status='Active' AND d.deleted_at IS NULL AND d.branch_id=$2 AND (d.join_date IS NULL OR d.join_date <= $3::date))`, e.EmployeeID, p.BranchID, e.WorkDate).Scan(&active)
		if err == sql.ErrNoRows || !active {
			fail(c, 400, "Ada karyawan yang tidak aktif atau tidak ditemukan.")
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		var start, end any
		if !e.Off {
			start = e.Start
			end = e.End
		}
		result, execErr := tx.ExecContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(employee_id,work_date) DO UPDATE SET start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,updated_by=EXCLUDED.updated_by,updated_at=now(),version=attendance_shifts.version+1 WHERE attendance_shifts.version=$9 AND attendance_shifts.branch_id=EXCLUDED.branch_id AND attendance_shifts.source<>'fixed'`, ksuid.New().String(), e.EmployeeID, e.WorkDate, p.BranchID, start, end, e.Off, actor.ID, e.Version)
		if execErr != nil {
			writeError(c, execErr)
			return
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			fail(c, 409, "Ada shift yang berubah atau berasal dari cabang lain. Unggah ulang CSV setelah memuat data terbaru.")
			return
		}
	}
	var branchName string
	_ = tx.QueryRowContext(c, `SELECT name FROM branches WHERE id=$1`, p.BranchID).Scan(&branchName)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shifts_imported','attendance','attendance_shift_period',$3,$4)`, ksuid.New().String(), actor.ID, p.BranchID, auditDisplaySummary(actor.Name, "attendance.shifts_imported", "attendance_shift_period", p.BranchID, p.Month+" untuk branch "+branchName, nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"imported": len(p.Entries), "status": "Draft"})
}
