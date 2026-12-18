package routes

import (
	"database/sql"
	"sort"
	"strconv"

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
			BranchID   string `json:"branchId"`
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
	if !attendanceMonth(p.Month) || len(p.Entries) < 1 || len(p.Entries) > 31000 {
		fail(c, 400, "Cabang, bulan, atau jumlah baris tidak valid (maksimal 31.000).")
		return
	}
	seen := map[string]bool{}
	branchIDs := map[string]bool{}
	for _, e := range p.Entries {
		branchID := p.BranchID
		if branchID == "" {
			branchID = e.BranchID
		}
		key := e.EmployeeID + "|" + e.WorkDate
		if branchID == "" || (e.BranchID != "" && e.BranchID != branchID) || e.EmployeeID == "" || !attendanceDate(e.WorkDate) || e.WorkDate[:7] != p.Month || e.WorkDate < attendanceToday() || !e.Off && (!attendanceTime(e.Start) || !attendanceTime(e.End) || e.End == e.Start) || seen[key] {
			fail(c, 400, "Baris import tidak valid, duplikat, atau tanggal sudah lewat.")
			return
		}
		seen[key] = true
		branchIDs[branchID] = true
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var active bool
	monthStart := p.Month + "-01"
	orderedBranches := make([]string, 0, len(branchIDs))
	for branchID := range branchIDs {
		orderedBranches = append(orderedBranches, branchID)
	}
	sort.Strings(orderedBranches)
	for _, branchID := range orderedBranches {
		err = tx.QueryRowContext(c, `SELECT status='Active' AND schedule_type='monthly' FROM branches WHERE id=$1`, branchID).Scan(&active)
		if err == sql.ErrNoRows || !active {
			fail(c, 400, "Cabang tidak aktif atau bukan Monthly Schedule.")
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		_, err = tx.ExecContext(c, `INSERT INTO attendance_shift_periods(id,branch_id,month_start,created_by) VALUES($1,$2,$3,$4) ON CONFLICT(branch_id,month_start) DO NOTHING`, ksuid.New().String(), branchID, monthStart, actor.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		var status string
		err = tx.QueryRowContext(c, `SELECT status FROM attendance_shift_periods WHERE branch_id=$1 AND month_start=$2 FOR UPDATE`, branchID, monthStart).Scan(&status)
		if err != nil {
			writeError(c, err)
			return
		}
		if status != "Draft" && status != "Published" {
			fail(c, 409, "Status periode tidak valid.")
			return
		}
		effExprImport := effectiveBranchExpr("d", "day.work_date")
		eligibleRows, queryErr := tx.QueryContext(c, `SELECT u.id,to_char(day.work_date,'YYYY-MM-DD')
			FROM employee_directory d JOIN users u ON u.id=d.linked_user_id
			CROSS JOIN LATERAL generate_series(GREATEST($2::date,$3::date,d.join_date), LEAST(($2::date + INTERVAL '1 month - 1 day')::date, COALESCE(d.resignation_date - INTERVAL '1 day', ($2::date + INTERVAL '1 month - 1 day')::date))::date, INTERVAL '1 day') AS day(work_date)
			WHERE `+effExprImport+`=$1 AND u.status='Active' AND NOT u.system_managed AND d.employment_status='Active' AND d.deleted_at IS NULL`, branchID, monthStart, attendanceToday())
		if queryErr != nil {
			writeError(c, queryErr)
			return
		}
		for eligibleRows.Next() {
			var employeeID, date string
			if err = eligibleRows.Scan(&employeeID, &date); err != nil {
				eligibleRows.Close()
				writeError(c, err)
				return
			}
			if !seen[employeeID+"|"+date] {
				eligibleRows.Close()
				fail(c, 400, "Matrix belum lengkap: karyawan atau tanggal eligible tidak ada.")
				return
			}
		}
		if err = eligibleRows.Err(); err != nil {
			eligibleRows.Close()
			writeError(c, err)
			return
		}
		eligibleRows.Close()
	}
	for _, e := range p.Entries {
		branchID := p.BranchID
		if branchID == "" {
			branchID = e.BranchID
		}
		effExprRow := effectiveBranchExpr("d", "$3")
		err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM users u JOIN employee_directory d ON d.linked_user_id=u.id WHERE u.id=$1 AND u.status='Active' AND NOT u.system_managed AND d.employment_status='Active' AND d.deleted_at IS NULL AND `+effExprRow+`=$2 AND (d.join_date IS NULL OR d.join_date <= $3::date) AND (d.resignation_date IS NULL OR d.resignation_date > $3::date))`, e.EmployeeID, branchID, e.WorkDate).Scan(&active)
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
		result, execErr := tx.ExecContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(employee_id,work_date) DO UPDATE SET start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,updated_by=EXCLUDED.updated_by,updated_at=now(),version=attendance_shifts.version+1 WHERE attendance_shifts.version=$9 AND attendance_shifts.branch_id=EXCLUDED.branch_id AND attendance_shifts.source<>'fixed'`, ksuid.New().String(), e.EmployeeID, e.WorkDate, branchID, start, end, e.Off, actor.ID, e.Version)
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
	for _, branchID := range orderedBranches {
		if _, err = tx.ExecContext(c, `UPDATE attendance_shift_periods SET version=version+1,updated_at=now() WHERE branch_id=$1 AND month_start=$2::date`, branchID, monthStart); err != nil {
			writeError(c, err)
			return
		}
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shifts_imported','attendance','attendance_shift_period',$3,$4)`, ksuid.New().String(), actor.ID, monthStart, auditDisplaySummary(actor.Name, "attendance.shifts_imported", "attendance_shift_period", monthStart, p.Month+" untuk "+strconv.Itoa(len(orderedBranches))+" cabang", nil, nil))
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
