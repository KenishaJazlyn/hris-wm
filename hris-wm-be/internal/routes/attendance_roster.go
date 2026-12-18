package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

// effectiveBranchExpr returns a SQL expression resolving the employee's effective branch_id
// on workDateExpr using employee_branch_transfers (both Scheduled and Applied).
// dirAlias must reference employee_directory (with columns id and branch_id).
func effectiveBranchExpr(dirAlias, workDateExpr string) string {
	return fmt.Sprintf(`COALESCE(
		(SELECT t.from_branch_id FROM employee_branch_transfers t
		 WHERE t.employee_id=%s.id AND t.status IN ('Scheduled','Applied') AND t.effective_date > (%s)::date
		 ORDER BY t.effective_date ASC, t.created_at ASC LIMIT 1),
		(SELECT t.to_branch_id FROM employee_branch_transfers t
		 WHERE t.employee_id=%s.id AND t.status IN ('Scheduled','Applied') AND t.effective_date <= (%s)::date
		 ORDER BY t.effective_date DESC, t.created_at DESC LIMIT 1),
		%s.branch_id
	)`, dirAlias, workDateExpr, dirAlias, workDateExpr, dirAlias)
}

type shiftDraftEntry struct {
	EmployeeID string `json:"employeeId"`
	BranchID   string `json:"branchId"`
	WorkDate   string `json:"workDate"`
	Code       string `json:"code"`
	Version    int    `json:"version"`
}

type shiftDraftRequest struct {
	Month    string            `json:"month"`
	BranchID string            `json:"branchId"`
	Entries  []shiftDraftEntry `json:"entries"`
}

type shiftTypeCatalogEntry struct {
	Code  string
	Name  string
	Start string
	End   string
	Off   bool
}

type branchTransferWindow struct {
	FromBranchID  string `json:"fromBranchId"`
	ToBranchID    string `json:"toBranchId"`
	EffectiveDate string `json:"effectiveDate"`
	Status        string `json:"status"`
}

func resolveEffectiveBranch(currentBranchID string, transfers []branchTransferWindow, workDate string) string {
	var nextTransfer *branchTransferWindow
	var prevTransfer *branchTransferWindow
	for i := range transfers {
		t := &transfers[i]
		if t.Status != "Scheduled" && t.Status != "Applied" {
			continue
		}
		if t.EffectiveDate > workDate {
			if nextTransfer == nil || t.EffectiveDate < nextTransfer.EffectiveDate {
				nextTransfer = t
			}
		} else {
			if prevTransfer == nil || t.EffectiveDate > prevTransfer.EffectiveDate {
				prevTransfer = t
			}
		}
	}
	if nextTransfer != nil {
		return nextTransfer.FromBranchID
	}
	if prevTransfer != nil {
		return prevTransfer.ToBranchID
	}
	return currentBranchID
}

func validateShiftDraftRequest(p shiftDraftRequest, today string, catalog map[string]shiftTypeCatalogEntry) (string, int) {
	if !attendanceMonth(p.Month) {
		return "Bulan tidak valid.", http.StatusBadRequest
	}
	if len(p.Entries) == 0 || len(p.Entries) > 31000 {
		return "Tidak ada perubahan draft untuk disimpan (maksimal 31.000 sel).", http.StatusBadRequest
	}
	seen := make(map[string]bool, len(p.Entries))
	for _, e := range p.Entries {
		branchID := p.BranchID
		if branchID == "" {
			branchID = e.BranchID
		}
		if branchID == "" || (p.BranchID != "" && e.BranchID != "" && e.BranchID != p.BranchID) {
			return "Cabang pada draft tidak valid atau di luar scope.", http.StatusBadRequest
		}
		if e.EmployeeID == "" {
			return "Employee ID wajib diisi.", http.StatusBadRequest
		}
		if !attendanceDate(e.WorkDate) || e.WorkDate[:7] != p.Month {
			return fmt.Sprintf("Tanggal %s berada di luar bulan %s.", e.WorkDate, p.Month), http.StatusBadRequest
		}
		if e.WorkDate < today {
			return fmt.Sprintf("Tanggal %s sudah lewat dan tidak dapat diubah.", e.WorkDate), http.StatusBadRequest
		}
		code := strings.ToUpper(strings.TrimSpace(e.Code))
		if _, exists := catalog[code]; !exists {
			return fmt.Sprintf("Kode shift '%s' tidak dikenal.", e.Code), http.StatusBadRequest
		}
		key := e.EmployeeID + "|" + e.WorkDate
		if seen[key] {
			return fmt.Sprintf("Terdapat assignment duplikat untuk %s pada %s.", e.EmployeeID, e.WorkDate), http.StatusBadRequest
		}
		seen[key] = true
	}
	return "", 0
}

func loadShiftTypeCatalog(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]shiftTypeCatalogEntry, error) {
	rows, err := q.QueryContext(ctx, `SELECT code, name, COALESCE(to_char(start_time,'HH24:MI'),''), COALESCE(to_char(end_time,'HH24:MI'),''), is_off FROM attendance_shift_types`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	catalog := map[string]shiftTypeCatalogEntry{}
	for rows.Next() {
		var t shiftTypeCatalogEntry
		if err := rows.Scan(&t.Code, &t.Name, &t.Start, &t.End, &t.Off); err != nil {
			return nil, err
		}
		catalog[strings.ToUpper(strings.TrimSpace(t.Code))] = t
	}
	return catalog, rows.Err()
}

func attendanceSaveDraft(c *gin.Context, a *auth.Service) {
	actor, _ := current(c)
	var p shiftDraftRequest
	if !bind(c, &p) {
		return
	}
	catalog, err := loadShiftTypeCatalog(c, a.DB)
	if err != nil {
		writeError(c, err)
		return
	}
	today := attendanceToday()
	if msg, status := validateShiftDraftRequest(p, today, catalog); msg != "" {
		fail(c, status, msg)
		return
	}
	branchIDs := map[string]bool{}
	for _, e := range p.Entries {
		b := p.BranchID
		if b == "" {
			b = e.BranchID
		}
		branchIDs[b] = true
	}
	orderedBranches := make([]string, 0, len(branchIDs))
	for b := range branchIDs {
		orderedBranches = append(orderedBranches, b)
	}
	sort.Strings(orderedBranches)

	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	monthStart := p.Month + "-01"
	periodVersions := map[string]int{}
	for _, branchID := range orderedBranches {
		var active bool
		err = tx.QueryRowContext(c, `SELECT status='Active' AND schedule_type='monthly' FROM branches WHERE id=$1`, branchID).Scan(&active)
		if err == sql.ErrNoRows || !active {
			fail(c, http.StatusBadRequest, "Cabang tidak aktif atau bukan Monthly Schedule.")
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO attendance_shift_periods(id,branch_id,month_start,created_by) VALUES($1,$2,$3,$4) ON CONFLICT(branch_id,month_start) DO NOTHING`, ksuid.New().String(), branchID, monthStart, actor.ID); err != nil {
			writeError(c, err)
			return
		}
		var status string
		var version int
		if err = tx.QueryRowContext(c, `SELECT status, version FROM attendance_shift_periods WHERE branch_id=$1 AND month_start=$2 FOR UPDATE`, branchID, monthStart).Scan(&status, &version); err != nil {
			writeError(c, err)
			return
		}
		if status != "Draft" && status != "Published" {
			fail(c, http.StatusConflict, "Status periode tidak valid.")
			return
		}
		periodVersions[branchID] = version
	}

	effExpr := effectiveBranchExpr("d", "$3")
	saved := make([]gin.H, 0, len(p.Entries))
	for _, e := range p.Entries {
		branchID := p.BranchID
		if branchID == "" {
			branchID = e.BranchID
		}
		code := strings.ToUpper(strings.TrimSpace(e.Code))
		shiftType := catalog[code]

		var eligible bool
		query := fmt.Sprintf(`SELECT EXISTS(
			SELECT 1 FROM users u
			JOIN employee_directory d ON d.linked_user_id=u.id
			WHERE u.id=$1 AND u.status='Active' AND NOT u.system_managed
			  AND d.employment_status='Active' AND d.deleted_at IS NULL
			  AND (d.join_date IS NULL OR d.join_date <= $3::date)
			  AND (d.resignation_date IS NULL OR d.resignation_date > $3::date)
			  AND %s = $2
		)`, effExpr)
		if err = tx.QueryRowContext(c, query, e.EmployeeID, branchID, e.WorkDate).Scan(&eligible); err != nil {
			writeError(c, err)
			return
		}
		if !eligible {
			fail(c, http.StatusBadRequest, fmt.Sprintf("Karyawan tidak eligible pada cabang %s tanggal %s.", branchID, e.WorkDate))
			return
		}

		var start, end any
		if !shiftType.Off {
			start = shiftType.Start
			end = shiftType.End
		}
		var id string
		var version int
		err = tx.QueryRowContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT(employee_id,work_date) DO UPDATE
			SET start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,
			    updated_by=EXCLUDED.updated_by,updated_at=now(),version=attendance_shifts.version+1
			WHERE attendance_shifts.version=$9 AND attendance_shifts.branch_id=EXCLUDED.branch_id AND attendance_shifts.source<>'fixed'
			RETURNING id,version`,
			ksuid.New().String(), e.EmployeeID, e.WorkDate, branchID, start, end, shiftType.Off, actor.ID, e.Version).Scan(&id, &version)
		if err == sql.ErrNoRows {
			fail(c, http.StatusConflict, fmt.Sprintf("Shift pada %s telah berubah oleh pengguna lain. Muat ulang halaman sebelum menyimpan ulang.", e.WorkDate))
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		saved = append(saved, gin.H{
			"id":         id,
			"employeeId": e.EmployeeID,
			"branchId":   branchID,
			"workDate":   e.WorkDate,
			"code":       code,
			"start":      shiftType.Start,
			"end":        shiftType.End,
			"off":        shiftType.Off,
			"version":    version,
		})
	}

	updatedVersions := map[string]int{}
	for _, branchID := range orderedBranches {
		var nextVersion int
		if err = tx.QueryRowContext(c, `UPDATE attendance_shift_periods SET version=version+1,updated_at=now() WHERE branch_id=$1 AND month_start=$2::date RETURNING version`, branchID, monthStart).Scan(&nextVersion); err != nil {
			writeError(c, err)
			return
		}
		updatedVersions[branchID] = nextVersion
	}

	meta, _ := json.Marshal(gin.H{
		"month":          p.Month,
		"branches":       orderedBranches,
		"savedCount":     len(saved),
		"periodVersions": updatedVersions,
		"previousVers":   periodVersions,
	})
	summary := auditDisplaySummary(actor.Name, "attendance.shift_draft_saved", "attendance_shift_period", monthStart, fmt.Sprintf("%s · %d sel draft disimpan", p.Month, len(saved)), nil, nil)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'attendance.shift_draft_saved','attendance','attendance_shift_period',$3,$4,$5)`, ksuid.New().String(), actor.ID, monthStart, meta, summary); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{
		"status":         "Draft",
		"saved":          len(saved),
		"items":          saved,
		"periodVersions": updatedVersions,
	})
}
