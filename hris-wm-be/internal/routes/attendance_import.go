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
		} `json:"entries"`
	}
	if !bind(c, &p) {
		return
	}
	if p.BranchID == "" || !attendanceMonth(p.Month) || len(p.Entries) < 1 || len(p.Entries) > 500 {
		fail(c, 400, "Cabang, bulan, atau jumlah baris tidak valid (maksimal 500).")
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
		err = tx.QueryRowContext(c, `SELECT status='Active' AND system_managed=false FROM users WHERE id=$1`, e.EmployeeID).Scan(&active)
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
		result, execErr := tx.ExecContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(employee_id,work_date) DO NOTHING`, ksuid.New().String(), e.EmployeeID, e.WorkDate, p.BranchID, start, end, e.Off, actor.ID)
		if execErr != nil {
			writeError(c, execErr)
			return
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			fail(c, 409, "Ada shift yang sudah tersimpan. Import dibatalkan seluruhnya.")
			return
		}
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shifts_imported','attendance','attendance_shift_period',$3,$4)`, ksuid.New().String(), actor.ID, p.BranchID, p.Month)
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
