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
	"github.com/lib/pq"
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

	type empScope struct {
		dirID           string
		branchID        string
		joinDate        string
		resignationDate string
	}
	empIDSet := map[string]bool{}
	empIDs := make([]string, 0, len(p.Entries))
	for _, e := range p.Entries {
		if !empIDSet[e.EmployeeID] {
			empIDSet[e.EmployeeID] = true
			empIDs = append(empIDs, e.EmployeeID)
		}
	}
	empMap := make(map[string]empScope, len(empIDs))
	dirIDs := make([]string, 0, len(empIDs))
	empRows, err := tx.QueryContext(c, `SELECT u.id, d.id, COALESCE(d.branch_id,''), COALESCE(to_char(d.join_date,'YYYY-MM-DD'),''), COALESCE(to_char(d.resignation_date,'YYYY-MM-DD'),'')
		FROM users u
		JOIN employee_directory d ON d.linked_user_id=u.id
		WHERE u.id = ANY($1) AND u.status='Active' AND NOT u.system_managed
		  AND d.employment_status='Active' AND d.deleted_at IS NULL`, pq.Array(empIDs))
	if err != nil {
		writeError(c, err)
		return
	}
	for empRows.Next() {
		var uid, dirID, branchID, joinDate, resignDate string
		if err = empRows.Scan(&uid, &dirID, &branchID, &joinDate, &resignDate); err != nil {
			empRows.Close()
			writeError(c, err)
			return
		}
		empMap[uid] = empScope{dirID: dirID, branchID: branchID, joinDate: joinDate, resignationDate: resignDate}
		dirIDs = append(dirIDs, dirID)
	}
	if err = empRows.Err(); err != nil {
		empRows.Close()
		writeError(c, err)
		return
	}
	empRows.Close()

	transfersByDir := make(map[string][]branchTransferWindow, len(dirIDs))
	if len(dirIDs) > 0 {
		trRows, trErr := tx.QueryContext(c, `SELECT employee_id, from_branch_id, to_branch_id, to_char(effective_date,'YYYY-MM-DD'), status
			FROM employee_branch_transfers
			WHERE employee_id = ANY($1) AND status IN ('Scheduled','Applied')
			ORDER BY effective_date ASC, created_at ASC`, pq.Array(dirIDs))
		if trErr != nil {
			writeError(c, trErr)
			return
		}
		for trRows.Next() {
			var dirID string
			var w branchTransferWindow
			if err = trRows.Scan(&dirID, &w.FromBranchID, &w.ToBranchID, &w.EffectiveDate, &w.Status); err != nil {
				trRows.Close()
				writeError(c, err)
				return
			}
			transfersByDir[dirID] = append(transfersByDir[dirID], w)
		}
		if err = trRows.Err(); err != nil {
			trRows.Close()
			writeError(c, err)
			return
		}
		trRows.Close()
	}

	type preparedEntry struct {
		id         string
		employeeID string
		branchID   string
		workDate   string
		code       string
		shiftType  shiftTypeCatalogEntry
		version    int
	}
	inserts := make([]preparedEntry, 0, len(p.Entries))
	updates := make([]preparedEntry, 0, len(p.Entries))
	entryByKey := make(map[string]preparedEntry, len(p.Entries))

	for _, e := range p.Entries {
		branchID := p.BranchID
		if branchID == "" {
			branchID = e.BranchID
		}
		emp, okEmp := empMap[e.EmployeeID]
		if !okEmp ||
			(emp.joinDate != "" && emp.joinDate > e.WorkDate) ||
			(emp.resignationDate != "" && emp.resignationDate <= e.WorkDate) ||
			resolveEffectiveBranch(emp.branchID, transfersByDir[emp.dirID], e.WorkDate) != branchID {
			fail(c, http.StatusBadRequest, fmt.Sprintf("Karyawan tidak eligible pada cabang %s tanggal %s.", branchID, e.WorkDate))
			return
		}
		code := strings.ToUpper(strings.TrimSpace(e.Code))
		pe := preparedEntry{
			id:         ksuid.New().String(),
			employeeID: e.EmployeeID,
			branchID:   branchID,
			workDate:   e.WorkDate,
			code:       code,
			shiftType:  catalog[code],
			version:    e.Version,
		}
		entryByKey[e.EmployeeID+"|"+e.WorkDate] = pe
		if e.Version == 0 {
			inserts = append(inserts, pe)
		} else {
			updates = append(updates, pe)
		}
	}

	saved := make([]gin.H, 0, len(p.Entries))
	if len(inserts) > 0 {
		ids := make([]string, len(inserts))
		eIDs := make([]string, len(inserts))
		wDates := make([]string, len(inserts))
		bIDs := make([]string, len(inserts))
		starts := make([]sql.NullString, len(inserts))
		ends := make([]sql.NullString, len(inserts))
		offs := make([]bool, len(inserts))
		for i, pe := range inserts {
			ids[i] = pe.id
			eIDs[i] = pe.employeeID
			wDates[i] = pe.workDate
			bIDs[i] = pe.branchID
			offs[i] = pe.shiftType.Off
			if !pe.shiftType.Off {
				starts[i] = sql.NullString{String: pe.shiftType.Start, Valid: true}
				ends[i] = sql.NullString{String: pe.shiftType.End, Valid: true}
			}
		}
		rows, insErr := tx.QueryContext(c, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by)
			SELECT u.id, u.employee_id, u.work_date, u.branch_id, u.start_time, u.end_time, u.is_off, $8
			FROM unnest($1::text[], $2::text[], $3::date[], $4::text[], $5::time[], $6::time[], $7::boolean[]) AS u(id, employee_id, work_date, branch_id, start_time, end_time, is_off)
			ON CONFLICT(employee_id,work_date) DO NOTHING
			RETURNING id, employee_id, to_char(work_date,'YYYY-MM-DD'), version`,
			pq.Array(ids), pq.Array(eIDs), pq.Array(wDates), pq.Array(bIDs), pq.Array(starts), pq.Array(ends), pq.Array(offs), actor.ID)
		if insErr != nil {
			writeError(c, insErr)
			return
		}
		insCount := 0
		for rows.Next() {
			var id, empID, workDate string
			var version int
			if err = rows.Scan(&id, &empID, &workDate, &version); err != nil {
				rows.Close()
				writeError(c, err)
				return
			}
			pe := entryByKey[empID+"|"+workDate]
			saved = append(saved, gin.H{
				"id":         id,
				"employeeId": empID,
				"branchId":   pe.branchID,
				"workDate":   workDate,
				"code":       pe.code,
				"start":      pe.shiftType.Start,
				"end":        pe.shiftType.End,
				"off":        pe.shiftType.Off,
				"version":    version,
			})
			insCount++
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		rows.Close()
		if insCount != len(inserts) {
			fail(c, http.StatusConflict, "Ada shift yang telah berubah oleh pengguna lain. Muat ulang halaman sebelum menyimpan ulang.")
			return
		}
	}

	if len(updates) > 0 {
		eIDs := make([]string, len(updates))
		wDates := make([]string, len(updates))
		bIDs := make([]string, len(updates))
		starts := make([]sql.NullString, len(updates))
		ends := make([]sql.NullString, len(updates))
		offs := make([]bool, len(updates))
		vers := make([]int, len(updates))
		for i, pe := range updates {
			eIDs[i] = pe.employeeID
			wDates[i] = pe.workDate
			bIDs[i] = pe.branchID
			offs[i] = pe.shiftType.Off
			vers[i] = pe.version
			if !pe.shiftType.Off {
				starts[i] = sql.NullString{String: pe.shiftType.Start, Valid: true}
				ends[i] = sql.NullString{String: pe.shiftType.End, Valid: true}
			}
		}
		rows, updErr := tx.QueryContext(c, `UPDATE attendance_shifts AS s
			SET start_time=u.start_time, end_time=u.end_time, is_off=u.is_off, updated_by=$8, updated_at=now(), version=s.version+1
			FROM unnest($1::text[], $2::date[], $3::text[], $4::time[], $5::time[], $6::boolean[], $7::int[]) AS u(employee_id, work_date, branch_id, start_time, end_time, is_off, expected_version)
			WHERE s.employee_id=u.employee_id AND s.work_date=u.work_date AND s.branch_id=u.branch_id AND s.version=u.expected_version AND s.source<>'fixed'
			RETURNING s.id, s.employee_id, to_char(s.work_date,'YYYY-MM-DD'), s.version`,
			pq.Array(eIDs), pq.Array(wDates), pq.Array(bIDs), pq.Array(starts), pq.Array(ends), pq.Array(offs), pq.Array(vers), actor.ID)
		if updErr != nil {
			writeError(c, updErr)
			return
		}
		updCount := 0
		for rows.Next() {
			var id, empID, workDate string
			var version int
			if err = rows.Scan(&id, &empID, &workDate, &version); err != nil {
				rows.Close()
				writeError(c, err)
				return
			}
			pe := entryByKey[empID+"|"+workDate]
			saved = append(saved, gin.H{
				"id":         id,
				"employeeId": empID,
				"branchId":   pe.branchID,
				"workDate":   workDate,
				"code":       pe.code,
				"start":      pe.shiftType.Start,
				"end":        pe.shiftType.End,
				"off":        pe.shiftType.Off,
				"version":    version,
			})
			updCount++
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		rows.Close()
		if updCount != len(updates) {
			fail(c, http.StatusConflict, "Ada shift yang telah berubah oleh pengguna lain. Muat ulang halaman sebelum menyimpan ulang.")
			return
		}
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
