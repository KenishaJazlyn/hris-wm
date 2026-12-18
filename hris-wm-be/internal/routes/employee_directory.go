package routes

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"github.com/xuri/excelize/v2"
	"hris-wm-be/internal/auth"
)

// employeeAuditChanges records changed values for public employment fields and masks private fields.
func directoryAuditDate(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.Format("2006-01-02")
}
func directoryAuditString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func employeeAuditChanges(before, after map[string]any, privateBefore, privateAfter map[string]json.RawMessage) (map[string]any, map[string]any, []string) {
	oldValues, newValues := map[string]any{}, map[string]any{}
	fields := []string{}
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	for k := range keys {
		if reflect.DeepEqual(before[k], after[k]) {
			continue
		}
		oldValues[k], newValues[k] = before[k], after[k]
		fields = append(fields, k)
	}
	for section, oldRaw := range privateBefore {
		var oldFields, newFields map[string]any
		_ = json.Unmarshal(oldRaw, &oldFields)
		_ = json.Unmarshal(privateAfter[section], &newFields)
		privateKeys := map[string]bool{}
		for k := range oldFields {
			privateKeys[k] = true
		}
		for k := range newFields {
			privateKeys[k] = true
		}
		for k := range privateKeys {
			if reflect.DeepEqual(oldFields[k], newFields[k]) {
				continue
			}
			key := section + "." + k
			oldValues[key], newValues[key] = "[Disamarkan]", "[Disamarkan]"
			fields = append(fields, key)
		}
	}
	sort.Strings(fields)
	return oldValues, newValues, fields
}

func employeeUpdateAudit(ctx context.Context, tx *sql.Tx, actorID, actorName, employeeID, employeeName string, before, after map[string]any, fields []string) error {
	beforeData, err := json.Marshal(before)
	if err != nil {
		return err
	}
	afterData, err := json.Marshal(after)
	if err != nil {
		return err
	}
	labels := map[string]string{
		"fullName": "Nama lengkap", "email": "Email perusahaan", "department": "Divisi", "position": "Jabatan",
		"employmentType": "Tipe pekerjaan", "managerId": "Atasan langsung", "joinDate": "Tanggal bergabung",
		"contractEnd": "Tanggal akhir kontrak", "profileRecords": "Data riwayat profil",
	}
	displayFields := make([]string, 0, len(fields))
	for _, field := range fields {
		if section, name, ok := strings.Cut(field, "."); ok {
			sections := map[string]string{"personal": "Personal", "identity": "Identitas & alamat", "payroll": "Payroll"}
			sectionLabel := sections[section]
			if sectionLabel == "" {
				sectionLabel = section
			}
			fieldLabel := labels[name]
			if fieldLabel == "" {
				fieldLabel = name
			}
			labels[field] = sectionLabel + " · " + fieldLabel
		}
		label := labels[field]
		if label == "" {
			label = field
		}
		displayFields = append(displayFields, label)
	}
	description := strings.Join(displayFields, ", ")
	if description == "" {
		description = "tidak ada perubahan nilai"
	}
	summary := fmt.Sprintf("%s memperbarui employee %s (%s). Field: %s.", actorName, employeeName, employeeID, description)
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'employee.updated','employee_directory','employee',$3,$4::jsonb,$5::jsonb,$6)`, ksuid.New().String(), actorID, employeeID, string(beforeData), string(afterData), summary)
	return err
}

//go:embed indonesia-regions.json
var directoryRegionsData []byte

type directoryRegion struct {
	Name      string            `json:"name"`
	Regencies []directoryRegion `json:"regencies"`
	Districts []directoryRegion `json:"districts"`
	Villages  []directoryRegion `json:"villages"`
}

var directoryRegions = func() []directoryRegion {
	var data struct {
		Provinces []directoryRegion `json:"provinces"`
	}
	if err := json.Unmarshal(directoryRegionsData, &data); err != nil {
		panic(err)
	}
	return data.Provinces
}()

func directoryAddressValid(identity map[string]any, prefix string) bool {
	levels := directoryRegions
	for _, suffix := range []string{"Province", "Regency", "District", "Village"} {
		name, _ := identity[prefix+suffix].(string)
		found := false
		for _, region := range levels {
			if region.Name != name {
				continue
			}
			found = true
			switch suffix {
			case "Province":
				levels = region.Regencies
			case "Regency":
				levels = region.Districts
			case "District":
				levels = region.Villages
			}
			break
		}
		if !found {
			return false
		}
	}
	return true
}
func directoryTodayWIB() string {
	return time.Now().In(time.FixedZone("WIB", 7*60*60)).Format("2006-01-02")
}
func directoryPhoneValid(value string) bool {
	return regexp.MustCompile(`^\+?[0-9][0-9 ()-]{6,19}[0-9]$`).MatchString(strings.TrimSpace(value))
}

type directoryEmployee struct {
	ID               string                  `json:"id"`
	EmployeeCode     string                  `json:"employeeCode"`
	FullName         string                  `json:"fullName"`
	Email            string                  `json:"email"`
	Department       string                  `json:"department"`
	BranchID         *string                 `json:"branchId"`
	BranchName       string                  `json:"branchName"`
	Position         string                  `json:"position"`
	EmploymentType   string                  `json:"employmentType"`
	EmploymentStatus string                  `json:"employmentStatus"`
	JoinDate         *string                 `json:"joinDate"`
	ContractEnd      *string                 `json:"contractEnd"`
	ManagerID        *string                 `json:"managerId"`
	ManagerName      string                  `json:"managerName,omitempty"`
	ResignDate       *string                 `json:"resignDate,omitempty"`
	ResignReason     string                  `json:"resignReason,omitempty"`
	History          []gin.H                 `json:"history,omitempty"`
	BranchTransfers  []gin.H                 `json:"branchTransfers,omitempty"`
	Personal         json.RawMessage         `json:"personal,omitempty"`
	Identity         json.RawMessage         `json:"identity,omitempty"`
	Payroll          json.RawMessage         `json:"payroll,omitempty"`
	Version          int                     `json:"version"`
	TotalSeeds        float64                 `json:"totalSeeds"`
	ActiveSeeds       float64                 `json:"activeSeeds"`
	WegrowPeriodStart string                  `json:"wegrowPeriodStart,omitempty"`
	WegrowPeriodEnd   string                  `json:"wegrowPeriodEnd,omitempty"`
	AccountAccess     *directoryAccountAccess `json:"accountAccess,omitempty"`
}

type directoryAccountAccess struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	ActivationStatus string   `json:"activationStatus"`
	SystemManaged    bool     `json:"systemManaged"`
	Roles            []string `json:"roles"`
}

func scanDirectoryListEmployee(row interface{ Scan(...any) error }) (directoryEmployee, error) {
	var e directoryEmployee
	err := row.Scan(&e.ID, &e.EmployeeCode, &e.FullName, &e.Email, &e.Department, &e.BranchID, &e.BranchName, &e.Position, &e.EmploymentType, &e.EmploymentStatus, &e.JoinDate, &e.ContractEnd, &e.ManagerID, &e.Personal, &e.Identity, &e.Payroll, &e.Version, &e.ResignDate, &e.ResignReason, &e.TotalSeeds, &e.ActiveSeeds)
	return e, err
}

func directoryCan(a *auth.Service, u auth.User, permission string) bool {
	return a.Can(u, "user.manage") || a.Can(u, "directory.employees."+permission)
}

const directoryColumns = `d.id,d.employee_code,d.full_name,d.email,d.department,d.branch_id,COALESCE(b.name,''),d.position,d.employment_type,d.employment_status,TO_CHAR(d.join_date,'YYYY-MM-DD'),TO_CHAR(d.contract_end,'YYYY-MM-DD'),d.manager_id,d.personal,d.identity,d.payroll,d.version,TO_CHAR(d.resignation_date,'YYYY-MM-DD'),d.resignation_reason`

func scanDirectoryEmployee(row interface{ Scan(...any) error }) (directoryEmployee, error) {
	var e directoryEmployee
	err := row.Scan(&e.ID, &e.EmployeeCode, &e.FullName, &e.Email, &e.Department, &e.BranchID, &e.BranchName, &e.Position, &e.EmploymentType, &e.EmploymentStatus, &e.JoinDate, &e.ContractEnd, &e.ManagerID, &e.Personal, &e.Identity, &e.Payroll, &e.Version, &e.ResignDate, &e.ResignReason)
	return e, err
}

func maskDirectory(e *directoryEmployee, a *auth.Service, u auth.User) {
	if !directoryCan(a, u, "view_personal") {
		e.Personal = nil
	}
	if !directoryCan(a, u, "view_identity") {
		e.Identity = nil
	}
	if !directoryCan(a, u, "view_payroll") {
		e.Payroll = nil
	}
}

func directoryList(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "read") {
		fail(c, 403, "Akses direktori tidak diizinkan.")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if limit < 1 {
		limit = 25
	}
	if limit > 250 {
		limit = 250
	}
	q := "%" + strings.ToLower(strings.TrimSpace(c.Query("q"))) + "%"
	status := c.DefaultQuery("status", "all")
	if !directoryCan(a, u, "view_personal") && !directoryCan(a, u, "view_identity") && !directoryCan(a, u, "view_payroll") && !directoryCan(a, u, "edit") {
		status = "Active"
	}
	branch := c.Query("branch")
	department := c.Query("department")
	kind := c.Query("type")
	where := ` WHERE d.deleted_at IS NULL AND ($1='' OR lower(d.full_name||' '||d.employee_code||' '||d.email||' '||d.position||' '||d.department) LIKE $1) AND ($2='all' OR d.employment_status=$2) AND ($3='' OR d.branch_id=$3) AND ($4='' OR d.department=$4) AND ($5='' OR d.employment_type=$5)`
	var total int
	if err := a.DB.QueryRowContext(c, "SELECT count(*) FROM employee_directory d"+where, q, status, branch, department, kind).Scan(&total); err != nil {
		writeError(c, err)
		return
	}
	var totalEmployees, activeEmployees, resignedEmployees, newJoiners int
	if err := a.DB.QueryRowContext(c, `SELECT count(*), count(*) FILTER (WHERE employment_status='Active'), count(*) FILTER (WHERE employment_status='Resigned'), count(*) FILTER (WHERE join_date BETWEEN CURRENT_DATE - 90 AND CURRENT_DATE) FROM employee_directory WHERE deleted_at IS NULL AND ($1 OR employment_status='Active')`, directoryCan(a, u, "edit") || directoryCan(a, u, "view_personal") || directoryCan(a, u, "view_identity") || directoryCan(a, u, "view_payroll")).Scan(&totalEmployees, &activeEmployees, &resignedEmployees, &newJoiners); err != nil {
		writeError(c, err)
		return
	}
	wgPeriod, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	rows, err := a.DB.QueryContext(c, "SELECT "+directoryColumns+",COALESCE(seed_summary.total_seeds,0),COALESCE(seed_summary.active_seeds,0) FROM employee_directory d LEFT JOIN branches b ON b.id=d.branch_id LEFT JOIN (SELECT c.owner_id,SUM(c.approved_seeds) AS total_seeds,SUM(CASE WHEN s.submitted_at >= $6 AND s.submitted_at < $7 THEN c.approved_seeds ELSE 0 END) AS active_seeds FROM wegrow_seed_credits c JOIN wegrow_submissions s ON s.id=c.submission_id LEFT JOIN employee_directory ed2 ON ed2.linked_user_id=c.owner_id AND ed2.deleted_at IS NULL WHERE s.status='Approved · Points credited' AND (ed2.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed2.join_date) GROUP BY c.owner_id) seed_summary ON seed_summary.owner_id=d.linked_user_id"+where+fmt.Sprintf(" ORDER BY d.full_name LIMIT %d OFFSET %d", limit, (page-1)*limit), q, status, branch, department, kind, wgPeriod.StartAt, wgPeriod.EndExclusive)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []directoryEmployee{}
	for rows.Next() {
		e, err := scanDirectoryListEmployee(rows)
		if err != nil {
			writeError(c, err)
			return
		}
		maskDirectory(&e, a, u)
		items = append(items, e)
	}
	if rows.Err() != nil {
		writeError(c, rows.Err())
		return
	}
	filterRows, err := a.DB.QueryContext(c, `SELECT DISTINCT d.department,d.employment_type,d.branch_id,COALESCE(b.name,'') FROM employee_directory d LEFT JOIN branches b ON b.id=d.branch_id WHERE d.deleted_at IS NULL AND ($1='all' OR d.employment_status=$1) ORDER BY 1,2,4`, status)
	if err != nil {
		writeError(c, err)
		return
	}
	departments, employmentTypes, filterBranches := []string{}, []string{}, []gin.H{}
	departmentSet, typeSet, branchSet := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for filterRows.Next() {
		var department, employmentType, branchName string
		var branchID sql.NullString
		if err = filterRows.Scan(&department, &employmentType, &branchID, &branchName); err != nil {
			filterRows.Close()
			writeError(c, err)
			return
		}
		if department != "" && !departmentSet[department] {
			departments = append(departments, department)
			departmentSet[department] = true
		}
		if employmentType != "" && !typeSet[employmentType] {
			employmentTypes = append(employmentTypes, employmentType)
			typeSet[employmentType] = true
		}
		if branchID.Valid && branchID.String != "" && !branchSet[branchID.String] {
			filterBranches = append(filterBranches, gin.H{"id": branchID.String, "name": branchName})
			branchSet[branchID.String] = true
		}
	}
	if err = filterRows.Err(); err != nil {
		filterRows.Close()
		writeError(c, err)
		return
	}
	filterRows.Close()
	ok(c, gin.H{"items": items, "summary": gin.H{"total": totalEmployees, "active": activeEmployees, "resigned": resignedEmployees, "newJoiners": newJoiners}, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}, "filters": gin.H{"departments": departments, "employmentTypes": employmentTypes, "branches": filterBranches}})
}

func csvSafe(value string) string {
	trimmed := strings.TrimLeft(value, "\t\r\n ")
	if strings.HasPrefix(trimmed, "=") || strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "@") {
		return "'" + value
	}
	return value
}

func directoryExport(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "export") {
		fail(c, http.StatusForbidden, "Akses export direktori tidak diizinkan.")
		return
	}
	includePrivate := a.Can(u, "user.manage") || a.Can(u, "directory.employees.export_private")
	branch := strings.TrimSpace(c.Query("branch"))
	if u.BranchID != nil && !a.Can(u, "user.manage") {
		if branch != "" && branch != *u.BranchID {
			branch = "__denied__"
		} else {
			branch = *u.BranchID
		}
	}
	q := "%" + strings.ToLower(strings.TrimSpace(c.Query("q"))) + "%"
	status := c.DefaultQuery("status", "all")
	if !includePrivate && !directoryCan(a, u, "edit") && !directoryCan(a, u, "view_personal") && !directoryCan(a, u, "view_identity") && !directoryCan(a, u, "view_payroll") {
		status = "Active"
	}
	department, kind := strings.TrimSpace(c.Query("department")), strings.TrimSpace(c.Query("type"))
	rows, err := a.DB.QueryContext(c, `SELECT d.employee_code,d.full_name,d.email,d.department,COALESCE(b.name,''),d.position,d.employment_type,d.employment_status,TO_CHAR(d.join_date,'YYYY-MM-DD'),TO_CHAR(d.contract_end,'YYYY-MM-DD'),d.personal::text,d.identity::text,d.payroll::text FROM employee_directory d LEFT JOIN branches b ON b.id=d.branch_id WHERE d.deleted_at IS NULL AND ($1='' OR lower(d.full_name||' '||d.employee_code||' '||d.email||' '||d.position||' '||d.department) LIKE $1) AND ($2='all' OR d.employment_status=$2) AND ($3='' OR d.branch_id=$3) AND ($4='' OR d.department=$4) AND ($5='' OR d.employment_type=$5) ORDER BY d.full_name,d.employee_code`, q, status, branch, department, kind)
	if err != nil {
		_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'employee.export_failed','employee_directory','employee_export','employee_directory',$3)`, ksuid.New().String(), u.ID, "Employee export gagal: backend query error.")
		writeError(c, err)
		return
	}
	defer rows.Close()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Employee Directory"
	if err = f.SetSheetName("Sheet1", sheet); err != nil {
		writeError(c, err)
		return
	}
	header := []string{"Employee ID", "Nama", "Email", "Divisi", "Branch", "Jabatan", "Tipe Kerja", "Status", "Tanggal Bergabung", "Akhir Kontrak"}
	if includePrivate {
		header = append(header, "Personal", "Identity", "Payroll")
	}
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "1E293B"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E2E8F0"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	for i, title := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err = f.SetCellValue(sheet, cell, title); err != nil {
			writeError(c, err)
			return
		}
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}
	_ = f.SetRowHeight(sheet, 1, 24)
	widths := []float64{16, 28, 30, 20, 20, 24, 15, 14, 18, 16, 40, 40, 40}
	for i := range header {
		colName, _ := excelize.ColumnNumberToName(i + 1)
		if i < len(widths) {
			_ = f.SetColWidth(sheet, colName, colName, widths[i])
		}
		_ = f.SetColStyle(sheet, colName, textStyle)
	}
	count := 0
	for rows.Next() {
		var values [13]sql.NullString
		args := make([]any, len(values))
		for i := range values {
			args[i] = &values[i]
		}
		if err = rows.Scan(args...); err != nil {
			writeError(c, err)
			return
		}
		excelRow := count + 2
		colLimit := 10
		if includePrivate {
			colLimit = 13
		}
		for i := 0; i < colLimit; i++ {
			cell, _ := excelize.CoordinatesToCellName(i+1, excelRow)
			if err = f.SetCellStr(sheet, cell, csvSafe(values[i].String)); err != nil {
				writeError(c, err)
				return
			}
		}
		count++
	}
	if err = rows.Err(); err != nil {
		_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'employee.export_failed','employee_directory','employee_export','employee_directory',$3)`, ksuid.New().String(), u.ID, "Employee export gagal saat membaca hasil.")
		writeError(c, err)
		return
	}
	lastCol, _ := excelize.ColumnNumberToName(len(header))
	lastRow := count + 1
	if lastRow < 1 {
		lastRow = 1
	}
	_ = f.AutoFilter(sheet, fmt.Sprintf("A1:%s%d", lastCol, lastRow), nil)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	buffer, err := f.WriteToBuffer()
	if err != nil {
		_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'employee.export_failed','employee_directory','employee_export','employee_directory',$3)`, ksuid.New().String(), u.ID, "Employee export gagal saat membuat file Excel.")
		writeError(c, err)
		return
	}
	filterSummary := url.Values{"q": {c.Query("q")}, "branch": {branch}, "department": {department}, "status": {status}, "type": {kind}}.Encode()
	if _, err = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'employee.export_succeeded','employee_directory','employee_export','employee_directory',$3)`, ksuid.New().String(), u.ID, fmt.Sprintf("Employee export berhasil; rows=%d; private=%t; filters=%s", count, includePrivate, filterSummary)); err != nil {
		log.Printf("employee export audit insert failed: %v", err)
		fail(c, http.StatusInternalServerError, "Audit export gagal disimpan; file tidak dibuat.")
		return
	}
	const xlsxMIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	c.Header("Content-Type", xlsxMIME)
	c.Header("Content-Disposition", `attachment; filename="employee_directory.xlsx"`)
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Export-Rows", strconv.Itoa(count))
	c.Data(http.StatusOK, xlsxMIME, buffer.Bytes())
}

func directoryDetail(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "read") {
		fail(c, 403, "Akses direktori tidak diizinkan.")
		return
	}
	query := `SELECT ` + directoryColumns + ` FROM employee_directory d LEFT JOIN branches b ON b.id=d.branch_id WHERE d.id=$1 AND d.deleted_at IS NULL`
	if !directoryCan(a, u, "edit") && !directoryCan(a, u, "view_personal") && !directoryCan(a, u, "view_identity") && !directoryCan(a, u, "view_payroll") {
		query += ` AND d.employment_status='Active'`
	}
	e, err := scanDirectoryEmployee(a.DB.QueryRowContext(c, query, c.Param("id")))
	if err == sql.ErrNoRows {
		fail(c, 404, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	maskDirectory(&e, a, u)
	if directoryCan(a, u, "view_personal") {
		records, err := loadDirectoryProfileRecords(c, a.DB, e.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		e.Personal, err = mergeDirectoryProfileRecords(e.Personal, records)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	if e.ManagerID != nil {
		_ = a.DB.QueryRowContext(c, `SELECT full_name FROM employee_directory WHERE id=$1 AND deleted_at IS NULL`, *e.ManagerID).Scan(&e.ManagerName)
	}
	if directoryCan(a, u, "edit") {
		wgPeriod, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
		if err != nil {
			writeError(c, err)
			return
		}
		e.WegrowPeriodStart = wgPeriod.StartDate
		e.WegrowPeriodEnd = wgPeriod.EndDate
		if err = a.DB.QueryRowContext(c, `SELECT COALESCE(SUM(c.approved_seeds),0),COALESCE(SUM(CASE WHEN s.submitted_at >= $2 AND s.submitted_at < $3 THEN c.approved_seeds ELSE 0 END),0) FROM wegrow_seed_credits c JOIN wegrow_submissions s ON s.id=c.submission_id JOIN employee_directory ed ON ed.linked_user_id=c.owner_id WHERE ed.id=$1 AND s.status='Approved · Points credited' AND (ed.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed.join_date)`, e.ID, wgPeriod.StartAt, wgPeriod.EndExclusive).Scan(&e.TotalSeeds, &e.ActiveSeeds); err != nil {
			writeError(c, err)
			return
		}
		var linked sql.NullString
		if err = a.DB.QueryRowContext(c, `SELECT linked_user_id FROM employee_directory WHERE id=$1`, e.ID).Scan(&linked); err != nil {
			writeError(c, err)
			return
		}
		if linked.Valid {
			account := &directoryAccountAccess{Roles: []string{}}
			if err = a.DB.QueryRowContext(c, `SELECT id,status,activation_status,system_managed FROM users WHERE id=$1`, linked.String).Scan(&account.ID, &account.Status, &account.ActivationStatus, &account.SystemManaged); err != nil {
				writeError(c, err)
				return
			}
			roleRows, roleErr := a.DB.QueryContext(c, `SELECT r.name FROM roles r JOIN user_roles ur ON ur.role_id=r.id WHERE ur.user_id=$1 ORDER BY r.name`, linked.String)
			if roleErr != nil {
				writeError(c, roleErr)
				return
			}
			for roleRows.Next() {
				var role string
				if roleErr = roleRows.Scan(&role); roleErr != nil {
					roleRows.Close()
					writeError(c, roleErr)
					return
				}
				account.Roles = append(account.Roles, role)
			}
			if roleErr = roleRows.Err(); roleErr != nil {
				roleRows.Close()
				writeError(c, roleErr)
				return
			}
			roleRows.Close()
			e.AccountAccess = account
		}
		e.History, err = directoryHistory(c, a.DB, e.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		e.BranchTransfers, err = directoryTransfers(c, a.DB, e.ID)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	ok(c, e)
}

func directorySelfProfile(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "profile.read_self") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	query := `SELECT ` + directoryColumns + ` FROM employee_directory d LEFT JOIN branches b ON b.id=d.branch_id WHERE d.linked_user_id=$1 AND d.deleted_at IS NULL`
	e, err := scanDirectoryEmployee(a.DB.QueryRowContext(c, query, u.ID))
	if err == sql.ErrNoRows {
		ok(c, gin.H{"linked": false, "account": u, "employee": nil})
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	records, err := loadDirectoryProfileRecords(c, a.DB, e.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	e.Personal, err = mergeDirectoryProfileRecords(e.Personal, records)
	if err != nil {
		writeError(c, err)
		return
	}
	if e.ManagerID != nil {
		_ = a.DB.QueryRowContext(c, `SELECT full_name FROM employee_directory WHERE id=$1 AND deleted_at IS NULL`, *e.ManagerID).Scan(&e.ManagerName)
	}
	wgPeriod, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	e.WegrowPeriodStart = wgPeriod.StartDate
	e.WegrowPeriodEnd = wgPeriod.EndDate
	if err = a.DB.QueryRowContext(c, `SELECT COALESCE(SUM(c.approved_seeds),0),COALESCE(SUM(CASE WHEN s.submitted_at >= $2 AND s.submitted_at < $3 THEN c.approved_seeds ELSE 0 END),0) FROM wegrow_seed_credits c JOIN wegrow_submissions s ON s.id=c.submission_id JOIN employee_directory ed ON ed.linked_user_id=c.owner_id WHERE ed.id=$1 AND s.status='Approved · Points credited' AND (ed.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed.join_date)`, e.ID, wgPeriod.StartAt, wgPeriod.EndExclusive).Scan(&e.TotalSeeds, &e.ActiveSeeds); err != nil {
		writeError(c, err)
		return
	}
	e.History, err = directoryHistory(c, a.DB, e.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	e.BranchTransfers, err = directoryTransfers(c, a.DB, e.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"linked": true, "account": u, "employee": e})
}

func directoryHistory(ctx context.Context, db *sql.DB, employeeID string) ([]gin.H, error) {
	rows, err := db.QueryContext(ctx, `SELECT e.action,e.details,e.created_at,COALESCE(u.name,'System') FROM employee_directory_events e LEFT JOIN users u ON u.id=e.actor_id WHERE e.employee_id=$1 ORDER BY e.created_at DESC LIMIT 100`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var action, actor string
		var details json.RawMessage
		var created time.Time
		if err = rows.Scan(&action, &details, &created, &actor); err != nil {
			return nil, err
		}
		var parsed any
		_ = json.Unmarshal(details, &parsed)
		items = append(items, gin.H{"action": action, "details": parsed, "createdAt": created, "actor": actor})
	}
	return items, rows.Err()
}
func directoryTransfers(ctx context.Context, db *sql.DB, employeeID string) ([]gin.H, error) {
	rows, err := db.QueryContext(ctx, `SELECT f.name,t.name,x.effective_date::text,x.reason,x.status,x.created_at FROM employee_branch_transfers x JOIN branches f ON f.id=x.from_branch_id JOIN branches t ON t.id=x.to_branch_id WHERE x.employee_id=$1 ORDER BY x.created_at DESC`, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var from, to, date, reason, status string
		var created time.Time
		if err = rows.Scan(&from, &to, &date, &reason, &status, &created); err != nil {
			return nil, err
		}
		items = append(items, gin.H{"from": from, "to": to, "effectiveDate": date, "reason": reason, "status": status, "createdAt": created})
	}
	return items, rows.Err()
}

func directorySave(c *gin.Context, a *auth.Service, create bool) {
	u, _ := current(c)
	permission := "edit"
	if create {
		permission = "create"
	}
	if !directoryCan(a, u, permission) {
		fail(c, 403, "Akses direktori tidak diizinkan.")
		return
	}
	var e directoryEmployee
	if !bind(c, &e) {
		return
	}
	e.FullName = strings.TrimSpace(e.FullName)
	e.Email = strings.TrimSpace(e.Email)
	e.Department = strings.TrimSpace(e.Department)
	e.Position = strings.TrimSpace(e.Position)
	if e.FullName == "" || len(e.FullName) > 160 || !validEmail(e.Email) || e.Department == "" || e.Position == "" || e.BranchID == nil || *e.BranchID == "" || (e.EmploymentType != "Permanent" && e.EmploymentType != "Contract" && e.EmploymentType != "Intern") {
		fail(c, 400, "Lengkapi nama, email perusahaan, divisi, posisi, cabang, dan tipe pekerjaan.")
		return
	}
	if e.EmploymentStatus == "" {
		e.EmploymentStatus = "Active"
	}
	if e.EmploymentStatus != "Active" && e.EmploymentStatus != "Inactive" && e.EmploymentStatus != "Resigned" {
		fail(c, 400, "Status karyawan tidak valid.")
		return
	}
	if e.EmploymentType != "Permanent" && (e.ContractEnd == nil || *e.ContractEnd == "" || e.JoinDate == nil || *e.ContractEnd < *e.JoinDate) {
		fail(c, 400, "Tanggal akhir kontrak wajib dan tidak boleh sebelum tanggal bergabung.")
		return
	}
	if e.JoinDate == nil || *e.JoinDate == "" {
		fail(c, 400, "Tanggal bergabung wajib diisi.")
		return
	}
	if _, err := time.Parse("2006-01-02", *e.JoinDate); err != nil {
		fail(c, 400, "Tanggal bergabung tidak valid.")
		return
	}
	if e.ContractEnd != nil && *e.ContractEnd != "" {
		if _, err := time.Parse("2006-01-02", *e.ContractEnd); err != nil {
			fail(c, 400, "Tanggal akhir kontrak tidak valid.")
			return
		}
	}
	if !directoryCan(a, u, "view_personal") || !directoryCan(a, u, "view_identity") || !directoryCan(a, u, "view_payroll") {
		fail(c, 403, "Akses create/edit harus mencakup kategori Personal, Identity, dan Payroll.")
		return
	}
	personal := map[string]any{}
	identity := map[string]any{}
	_ = json.Unmarshal(e.Personal, &personal)
	_ = json.Unmarshal(e.Identity, &identity)
	personalEmail, _ := personal["personalEmail"].(string)
	phone, _ := personal["phone"].(string)
	birthday, _ := personal["birthday"].(string)
	for _, key := range []string{"firstName", "lastName", "birthPlace", "birthday", "gender"} {
		value, _ := personal[key].(string)
		if strings.TrimSpace(value) == "" {
			fail(c, 400, "Lengkapi seluruh field wajib pada Data Personal.")
			return
		}
	}
	if !validEmail(personalEmail) || !directoryPhoneValid(phone) {
		fail(c, 400, "Email pribadi dan nomor handphone wajib diisi dengan format valid.")
		return
	}
	if _, err := time.Parse("2006-01-02", birthday); err != nil {
		fail(c, 400, "Tanggal lahir tidak valid.")
		return
	}
	nik, _ := identity["nik"].(string)
	if !regexp.MustCompile(`^\d{16}$`).MatchString(nik) {
		fail(c, 400, "NIK wajib berisi 16 digit.")
		return
	}
	var duplicate bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE lower(email)=lower($1) AND id<>$2 AND deleted_at IS NULL)`, e.Email, c.Param("id")).Scan(&duplicate); err != nil {
		writeError(c, err)
		return
	}
	if duplicate {
		fail(c, 409, "Email perusahaan sudah digunakan karyawan lain.")
		return
	}
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE identity->>'nik'=$1 AND id<>$2 AND deleted_at IS NULL)`, nik, c.Param("id")).Scan(&duplicate); err != nil {
		writeError(c, err)
		return
	}
	if duplicate {
		fail(c, 409, "NIK sudah digunakan karyawan lain.")
		return
	}
	passport, _ := identity["passportNumber"].(string)
	passportExpiry, _ := identity["passportExpiry"].(string)
	if (passport == "") != (passportExpiry == "") {
		fail(c, 400, "Nomor paspor dan masa berlaku harus diisi bersama.")
		return
	}
	if passportExpiry != "" {
		if _, err := time.Parse("2006-01-02", passportExpiry); err != nil {
			fail(c, 400, "Tanggal masa berlaku paspor tidak valid.")
			return
		}
	}
	sameAddress, _ := identity["domicileSame"].(bool)
	addressPrefix := []string{"ktp"}
	if !sameAddress {
		addressPrefix = append(addressPrefix, "domicile")
	}
	for _, prefix := range addressPrefix {
		if !directoryAddressValid(identity, prefix) {
			fail(c, 400, "Hierarki alamat tidak valid. Pilih ulang wilayah sesuai induknya.")
			return
		}
		for _, suffix := range []string{"Province", "Regency", "District", "Village", "Street", "Postal"} {
			value, _ := identity[prefix+suffix].(string)
			if strings.TrimSpace(value) == "" {
				fail(c, 400, "Lengkapi alamat KTP dan alamat domisili pada form.")
				return
			}
			if suffix == "Postal" && !regexp.MustCompile(`^\d{5}$`).MatchString(value) {
				fail(c, 400, "Kode pos harus berisi 5 digit.")
				return
			}
		}
	}
	cleanPersonal, profileRecords, hasProfileRecords, err := splitDirectoryProfileRecords(e.Personal)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	e.Personal = cleanPersonal
	if e.ManagerID != nil {
		var managerExists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE id=$1 AND id<>$2 AND employment_status='Active' AND deleted_at IS NULL)`, *e.ManagerID, c.Param("id")).Scan(&managerExists); err != nil {
			writeError(c, err)
			return
		}
		if !managerExists {
			fail(c, 400, "Atasan langsung harus karyawan aktif lain.")
			return
		}
	}
	var branchActive bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1 AND status='Active')`, *e.BranchID).Scan(&branchActive); err != nil {
		writeError(c, err)
		return
	}
	if !branchActive {
		fail(c, 400, "Cabang harus aktif.")
		return
	}
	if !directoryCan(a, u, "view_personal") {
		e.Personal = nil
	}
	if !directoryCan(a, u, "view_identity") {
		e.Identity = nil
	}
	if !directoryCan(a, u, "view_payroll") {
		e.Payroll = nil
	}
	if create {
		tx, err := a.DB.BeginTx(c, nil)
		if err != nil {
			writeError(c, err)
			return
		}
		defer tx.Rollback()
		if err = lockEmployeeManagerGraph(c, tx); err != nil {
			writeError(c, err)
			return
		}
		e.EmployeeCode, err = nextDirectoryCode(c, tx, *e.BranchID, e.Position)
		if err != nil {
			writeError(c, err)
			return
		}
		e.ID = "emp-" + ksuid.New().String()
		if e.ManagerID != nil {
			cycle, cycleErr := directoryManagerCycle(c, tx, e.ID, *e.ManagerID)
			if cycleErr != nil {
				writeError(c, cycleErr)
				return
			}
			if cycle {
				fail(c, http.StatusBadRequest, "Atasan langsung tidak eligible atau membentuk siklus reporting line.")
				return
			}
		}
		if len(e.Personal) == 0 {
			e.Personal = json.RawMessage(`{}`)
		}
		if len(e.Identity) == 0 {
			e.Identity = json.RawMessage(`{}`)
		}
		if len(e.Payroll) == 0 {
			e.Payroll = json.RawMessage(`{}`)
		}
		err = tx.QueryRowContext(c, `INSERT INTO employee_directory(id,employee_code,full_name,email,department,branch_id,position,employment_type,employment_status,join_date,contract_end,manager_id,personal,identity,payroll) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'Active',NULLIF($9,'')::date,NULLIF($10,'')::date,$11,$12,$13,$14) RETURNING version`, e.ID, e.EmployeeCode, e.FullName, e.Email, e.Department, e.BranchID, e.Position, e.EmploymentType, dateString(e.JoinDate), dateString(e.ContractEnd), e.ManagerID, jsonValue(e.Personal), jsonValue(e.Identity), jsonValue(e.Payroll)).Scan(&e.Version)
		if err != nil {
			writeError(c, err)
			return
		}
		if hasProfileRecords {
			if err = persistDirectoryProfileRecords(c, tx, e.ID, profileRecords); err != nil {
				writeError(c, err)
				return
			}
		}
		if err = directoryEvent(c, tx, e.ID, u.ID, "employee.created", gin.H{"employeeCode": e.EmployeeCode}); err != nil {
			writeError(c, err)
			return
		}
		if err = directoryAudit(c, tx, u.ID, "employee.created", e.ID, "Employee master created"); err != nil {
			writeError(c, err)
			return
		}
		if err = tx.Commit(); err != nil {
			writeError(c, err)
			return
		}
	} else {
		if !directoryCan(a, u, "view_personal") || !directoryCan(a, u, "view_identity") || !directoryCan(a, u, "view_payroll") {
			fail(c, 403, "Akses edit harus mencakup Personal, Identity, dan Payroll.")
			return
		}
		e.ID = c.Param("id")
		tx, err := a.DB.BeginTx(c, nil)
		if err != nil {
			writeError(c, err)
			return
		}
		defer tx.Rollback()
		if err = lockEmployeeManagerGraph(c, tx); err != nil {
			writeError(c, err)
			return
		}
		var currentBranch, currentName, currentEmail, currentDepartment, currentPosition, currentType string
		var currentJoinDate, currentContractEnd sql.NullTime
		var currentManager sql.NullString
		var beforePersonal, beforeIdentity, beforePayroll json.RawMessage
		if err = tx.QueryRowContext(c, `SELECT branch_id,full_name,email,department,position,employment_type,join_date,contract_end,manager_id,personal,identity,payroll FROM employee_directory WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, e.ID).Scan(&currentBranch, &currentName, &currentEmail, &currentDepartment, &currentPosition, &currentType, &currentJoinDate, &currentContractEnd, &currentManager, &beforePersonal, &beforeIdentity, &beforePayroll); err == sql.ErrNoRows {
			fail(c, 404, "Karyawan tidak ditemukan.")
			return
		} else if err != nil {
			writeError(c, err)
			return
		}
		var oldProfileRecords map[string][]map[string]string
		if hasProfileRecords {
			oldProfileRecords, err = loadDirectoryProfileRecordsTx(c, tx, e.ID)
			if err != nil {
				writeError(c, err)
				return
			}
		}
		if currentBranch != *e.BranchID {
			fail(c, 400, "Perubahan cabang harus dilakukan melalui Transfer Branch.")
			return
		}
		if e.ManagerID != nil {
			cycle, cycleErr := directoryManagerCycle(c, tx, e.ID, *e.ManagerID)
			if cycleErr != nil {
				writeError(c, cycleErr)
				return
			}
			if cycle {
				fail(c, http.StatusBadRequest, "Atasan langsung tidak eligible atau membentuk siklus reporting line.")
				return
			}
		}
		err = tx.QueryRowContext(c, `UPDATE employee_directory SET full_name=$2,email=$3,department=$4,position=$5,employment_type=$6,join_date=NULLIF($7,'')::date,contract_end=NULLIF($8,'')::date,manager_id=$9,personal=$10::jsonb,identity=$11::jsonb,payroll=$12::jsonb,version=version+1,updated_at=now() WHERE id=$1 AND version=$13 AND deleted_at IS NULL RETURNING employee_code,employment_status,branch_id,version`, e.ID, e.FullName, e.Email, e.Department, e.Position, e.EmploymentType, dateString(e.JoinDate), dateString(e.ContractEnd), e.ManagerID, jsonValue(e.Personal), jsonValue(e.Identity), jsonValue(e.Payroll), e.Version).Scan(&e.EmployeeCode, &e.EmploymentStatus, &currentBranch, &e.Version)
		if err == sql.ErrNoRows {
			fail(c, http.StatusConflict, "Data berubah atau karyawan tidak ditemukan. Muat ulang lalu coba lagi.")
			return
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if hasProfileRecords {
			if err = persistDirectoryProfileRecords(c, tx, e.ID, profileRecords); err != nil {
				writeError(c, err)
				return
			}
		}
		if _, err = tx.ExecContext(c, `UPDATE users SET name=$2,email=$3,department=$4 WHERE id=(SELECT linked_user_id FROM employee_directory WHERE id=$1)`, e.ID, e.FullName, e.Email, e.Department); err != nil {
			writeError(c, err)
			return
		}
		oldValues, newValues, auditFields := employeeAuditChanges(
			map[string]any{"fullName": currentName, "email": currentEmail, "department": currentDepartment, "position": currentPosition, "employmentType": currentType, "managerId": currentManager.String, "joinDate": directoryAuditDate(currentJoinDate), "contractEnd": directoryAuditDate(currentContractEnd)},
			map[string]any{"fullName": e.FullName, "email": e.Email, "department": e.Department, "position": e.Position, "employmentType": e.EmploymentType, "managerId": directoryAuditString(e.ManagerID), "joinDate": dateString(e.JoinDate), "contractEnd": dateString(e.ContractEnd)},
			map[string]json.RawMessage{"personal": beforePersonal, "identity": beforeIdentity, "payroll": beforePayroll},
			map[string]json.RawMessage{"personal": e.Personal, "identity": e.Identity, "payroll": e.Payroll},
		)
		if hasProfileRecords && !reflect.DeepEqual(oldProfileRecords, profileRecords) {
			for section, oldRows := range oldProfileRecords {
				newRows := profileRecords[section]
				if !reflect.DeepEqual(oldRows, newRows) {
					oldValues["profileRecords."+section] = oldRows
					newValues["profileRecords."+section] = newRows
					auditFields = append(auditFields, "profileRecords."+section)
				}
			}
		}
		if err = directoryEvent(c, tx, e.ID, u.ID, "employee.updated", gin.H{"changedFields": auditFields, "before": oldValues, "after": newValues}); err != nil {
			writeError(c, err)
			return
		}
		if err = employeeUpdateAudit(c, tx, u.ID, u.Name, e.ID, e.FullName, oldValues, newValues, auditFields); err != nil {
			writeError(c, err)
			return
		}
		if err = tx.Commit(); err != nil {
			writeError(c, err)
			return
		}
	}
	if directoryCan(a, u, "view_personal") {
		records, err := loadDirectoryProfileRecords(c, a.DB, e.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		e.Personal, err = mergeDirectoryProfileRecords(e.Personal, records)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	ok(c, e)
}

func directoryTransfer(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "transfer_branch") {
		fail(c, 403, "Akses transfer cabang tidak diizinkan.")
		return
	}
	var p struct {
		DestinationBranchID string `json:"destinationBranchId"`
		EffectiveDate       string `json:"effectiveDate"`
		Reason              string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	date, err := time.Parse("2006-01-02", p.EffectiveDate)
	if err != nil || p.Reason == "" || len(p.Reason) > 1000 {
		fail(c, 400, "Tanggal efektif dan alasan transfer wajib diisi.")
		return
	}
	today := directoryTodayWIB()
	if p.EffectiveDate < today {
		fail(c, 400, "Tanggal transfer tidak boleh di masa lalu.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var from sql.NullString
	var status string
	var resignDate sql.NullTime
	err = tx.QueryRowContext(c, `SELECT branch_id,employment_status,resignation_date FROM employee_directory WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, c.Param("id")).Scan(&from, &status, &resignDate)
	if err == sql.ErrNoRows {
		fail(c, 404, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Active" || resignDate.Valid {
		fail(c, 409, "Transfer hanya tersedia untuk karyawan aktif tanpa resign terjadwal.")
		return
	}
	if !from.Valid {
		fail(c, 400, "Cabang saat ini belum ditetapkan. Tetapkan cabang karyawan sebelum transfer.")
		return
	}
	if from.String == p.DestinationBranchID {
		fail(c, 400, "Cabang tujuan harus berbeda dari cabang saat ini.")
		return
	}
	var destinationName string
	if err = tx.QueryRowContext(c, `SELECT name FROM branches WHERE id=$1 AND status='Active'`, p.DestinationBranchID).Scan(&destinationName); err == sql.ErrNoRows {
		fail(c, 400, "Cabang tujuan tidak aktif atau tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	var pending bool
	if err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_branch_transfers WHERE employee_id=$1 AND status='Scheduled')`, c.Param("id")).Scan(&pending); err != nil {
		writeError(c, err)
		return
	}
	if pending {
		fail(c, 409, "Karyawan sudah memiliki transfer yang menunggu efektif.")
		return
	}
	id := ksuid.New().String()
	_, err = tx.ExecContext(c, `INSERT INTO employee_branch_transfers(id,employee_id,from_branch_id,to_branch_id,effective_date,reason,created_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, c.Param("id"), from, p.DestinationBranchID, date, p.Reason, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = directoryEvent(c, tx, c.Param("id"), u.ID, "employee.branch_transfer_scheduled", gin.H{"fromBranchId": from.String, "toBranchId": p.DestinationBranchID, "destination": destinationName, "effectiveDate": p.EffectiveDate, "reason": p.Reason}); err != nil {
		writeError(c, err)
		return
	}
	if err = directoryAudit(c, tx, u.ID, "employee.branch_transfer_scheduled", c.Param("id"), from.String+" → "+p.DestinationBranchID+" · "+p.EffectiveDate); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	if err = applyDueEmployeeTransitions(c.Request.Context(), a.DB); err != nil {
		writeError(c, err)
		return
	}
	transferStatus := "Scheduled"
	if p.EffectiveDate <= directoryTodayWIB() {
		transferStatus = "Applied"
	}
	ok(c, gin.H{"id": id, "employeeId": c.Param("id"), "fromBranchId": from.String, "toBranchId": p.DestinationBranchID, "effectiveDate": p.EffectiveDate, "status": transferStatus})
}

func directoryResign(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "resign") {
		fail(c, 403, "Akses resign tidak diizinkan.")
		return
	}
	var p struct {
		EffectiveDate string `json:"effectiveDate"`
		Reason        string `json:"reason"`
		Status        string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if p.Status == "" {
		p.Status = "Resigned"
	}
	if p.Status != "Inactive" && p.Status != "Resigned" {
		fail(c, 400, "Status harus Inactive atau Resigned.")
		return
	}
	resignDate, err := time.Parse("2006-01-02", p.EffectiveDate)
	if err != nil || len(p.Reason) > 1000 {
		fail(c, 400, "Tanggal efektif wajib diisi dan alasan maksimal 1000 karakter.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var status string
	var joinDate sql.NullTime
	var already sql.NullTime
	var linked sql.NullString
	err = tx.QueryRowContext(c, `SELECT employment_status,join_date,resignation_date,linked_user_id FROM employee_directory WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, c.Param("id")).Scan(&status, &joinDate, &already, &linked)
	if err == sql.ErrNoRows {
		fail(c, 404, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Active" || already.Valid {
		fail(c, 409, "Karyawan sudah tidak aktif atau resign sudah dijadwalkan.")
		return
	}
	if joinDate.Valid && resignDate.Before(joinDate.Time) {
		fail(c, 400, "Tanggal resign tidak boleh sebelum tanggal bergabung.")
		return
	}
	var pendingTransfer bool
	if err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_branch_transfers WHERE employee_id=$1 AND status='Scheduled')`, c.Param("id")).Scan(&pendingTransfer); err != nil {
		writeError(c, err)
		return
	}
	if pendingTransfer {
		fail(c, 409, "Selesaikan transfer cabang yang masih terjadwal sebelum menjadwalkan resign.")
		return
	}
	_, err = tx.ExecContext(c, `UPDATE employee_directory SET resignation_date=$2,resignation_reason=$3,resignation_by=$4,scheduled_employment_status=$5,version=version+1,updated_at=now() WHERE id=$1`, c.Param("id"), resignDate, p.Reason, u.ID, p.Status)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = directoryEvent(c, tx, c.Param("id"), u.ID, "employee.status_scheduled", gin.H{"status": p.Status, "effectiveDate": p.EffectiveDate, "reason": p.Reason}); err != nil {
		writeError(c, err)
		return
	}
	if err = directoryAudit(c, tx, u.ID, "employee.status_scheduled", c.Param("id"), p.Status+" · "+p.EffectiveDate+" · "+p.Reason); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	if err = applyDueEmployeeTransitions(c.Request.Context(), a.DB); err != nil {
		// The resignation schedule is already committed. Leave the transition
		// for the background worker to retry instead of returning a misleading
		// 500 that may cause the client to submit the schedule again.
		log.Printf("employee resignation transition pending: employee=%s error=%v", c.Param("id"), err)
	}
	resignationStatus := "Scheduled"
	if p.EffectiveDate <= directoryTodayWIB() {
		resignationStatus = p.Status
	}
	ok(c, gin.H{"employeeId": c.Param("id"), "effectiveDate": p.EffectiveDate, "reason": p.Reason, "status": resignationStatus})
}

func directoryDelete(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "delete") {
		fail(c, 403, "Akses hapus karyawan tidak diizinkan.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRowContext(c, `SELECT employment_status FROM employee_directory WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, c.Param("id")).Scan(&status)
	if err == sql.ErrNoRows {
		fail(c, 404, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Resigned" {
		fail(c, 409, "Hanya karyawan resigned yang dapat dihapus.")
		return
	}
	_, err = tx.ExecContext(c, `UPDATE employee_directory SET deleted_at=now(),version=version+1,updated_at=now() WHERE id=$1`, c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = directoryEvent(c, tx, c.Param("id"), u.ID, "employee.deleted", gin.H{"softDelete": true}); err != nil {
		writeError(c, err)
		return
	}
	if err = directoryAudit(c, tx, u.ID, "employee.deleted", c.Param("id"), "Employee soft deleted"); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"deleted": true})
}

func directoryProfileRecords(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "edit") {
		fail(c, 403, "Akses edit profil karyawan tidak diizinkan.")
		return
	}
	var p struct {
		Section string              `json:"section"`
		Rows    []map[string]string `json:"rows"`
		Version int                 `json:"version"`
		Change  string              `json:"change"`
	}
	if !bind(c, &p) {
		return
	}
	required := map[string][]string{
		"family": {"name"}, "emergency": {"name", "phone"}, "formal": {"institution"},
		"informal": {"name"}, "experience": {"company"}, "additional": {"label", "value"},
	}
	if _, ok := required[p.Section]; !ok || len(p.Rows) > 100 || p.Change != "added" && p.Change != "updated" && p.Change != "removed" {
		fail(c, http.StatusBadRequest, "Data profil karyawan tidak valid.")
		return
	}
	for _, row := range p.Rows {
		for _, key := range required[p.Section] {
			if strings.TrimSpace(row[key]) == "" {
				fail(c, http.StatusBadRequest, "Lengkapi field wajib pada data profil.")
				return
			}
		}
	}
	if err := validateDirectoryProfileRecords(p.Section, p.Rows); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var version int
	err = tx.QueryRowContext(c, `SELECT version FROM employee_directory WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, c.Param("id")).Scan(&version)
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if p.Version != version {
		fail(c, http.StatusConflict, "Data employee berubah. Muat ulang sebelum menyimpan.")
		return
	}
	if err = replaceDirectoryProfileRecords(c, tx, c.Param("id"), p.Section, p.Rows); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE employee_directory SET version=version+1,updated_at=now() WHERE id=$1`, c.Param("id")); err != nil {
		writeError(c, err)
		return
	}
	if err = directoryEvent(c, tx, c.Param("id"), u.ID, "employee.profile_"+p.Change, gin.H{"section": p.Section, "recordCount": len(p.Rows)}); err != nil {
		writeError(c, err)
		return
	}
	if err = directoryAudit(c, tx, u.ID, "employee.profile_"+p.Change, c.Param("id"), p.Section); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"version": version + 1, "rows": p.Rows})
}

// RunEmployeeTransitions applies scheduled changes even when no user is active.
func RunEmployeeTransitions(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := applyDueEmployeeTransitions(runCtx, db)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("employee transitions: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func applyDueEmployeeTransitions(ctx context.Context, db *sql.DB) error {
	var due bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM employee_branch_transfers WHERE status='Scheduled' AND effective_date<=(now() AT TIME ZONE 'Asia/Jakarta')::date) OR EXISTS(SELECT 1 FROM employee_directory WHERE employment_status='Active' AND resignation_date<=(now() AT TIME ZONE 'Asia/Jakarta')::date AND resignation_by IS NOT NULL AND deleted_at IS NULL)`).Scan(&due); err != nil {
		return err
	}
	if !due {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	type transfer struct{ id, employee, from, to, actor string }
	rows, err := tx.QueryContext(ctx, `SELECT t.id,t.employee_id,t.from_branch_id,t.to_branch_id,t.created_by FROM employee_branch_transfers t JOIN employee_directory d ON d.id=t.employee_id WHERE t.status='Scheduled' AND t.effective_date<=(now() AT TIME ZONE 'Asia/Jakarta')::date AND d.employment_status='Active' AND d.deleted_at IS NULL FOR UPDATE OF t SKIP LOCKED`)
	if err != nil {
		return err
	}
	pending := []transfer{}
	for rows.Next() {
		var item transfer
		if err = rows.Scan(&item.id, &item.employee, &item.from, &item.to, &item.actor); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, item)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, item := range pending {
		if _, err = tx.ExecContext(ctx, `UPDATE employee_directory SET branch_id=$2,version=version+1,updated_at=now() WHERE id=$1`, item.employee, item.to); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE users SET branch_id=$2 WHERE id=(SELECT linked_user_id FROM employee_directory WHERE id=$1)`, item.employee, item.to); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE employee_branch_transfers SET status='Applied',applied_at=now() WHERE id=$1`, item.id); err != nil {
			return err
		}
		details, _ := json.Marshal(gin.H{"fromBranchId": item.from, "toBranchId": item.to})
		if err = directoryEvent(ctx, tx, item.employee, item.actor, "employee.branch_transfer_effective", details); err != nil {
			return err
		}
		if err = directoryAudit(ctx, tx, item.actor, "employee.branch_transfer_effective", item.employee, item.from+" → "+item.to); err != nil {
			return err
		}
	}
	type resignation struct{ employee, actor, reason, target string }
	rrows, err := tx.QueryContext(ctx, `SELECT id,resignation_by,resignation_reason,COALESCE(scheduled_employment_status,'Resigned') FROM employee_directory WHERE employment_status='Active' AND resignation_date<=(now() AT TIME ZONE 'Asia/Jakarta')::date AND resignation_by IS NOT NULL AND deleted_at IS NULL FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return err
	}
	resignations := []resignation{}
	for rrows.Next() {
		var item resignation
		if err = rrows.Scan(&item.employee, &item.actor, &item.reason, &item.target); err != nil {
			rrows.Close()
			return err
		}
		resignations = append(resignations, item)
	}
	if err = rrows.Err(); err != nil {
		rrows.Close()
		return err
	}
	rrows.Close()
	for _, item := range resignations {
		if _, err = tx.ExecContext(ctx, `UPDATE employee_directory SET employment_status=$2,scheduled_employment_status=NULL,version=version+1,updated_at=now() WHERE id=$1`, item.employee, item.target); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE users SET status='Inactive' WHERE id=(SELECT linked_user_id FROM employee_directory WHERE id=$1)`, item.employee); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=(SELECT linked_user_id FROM employee_directory WHERE id=$1)`, item.employee); err != nil {
			return err
		}
		details, _ := json.Marshal(gin.H{"reason": item.reason, "status": item.target})
		event := "employee.resigned"
		if item.target == "Inactive" {
			event = "employee.inactive"
		}
		if err = directoryEvent(ctx, tx, item.employee, item.actor, event, details); err != nil {
			return err
		}
		if err = directoryAudit(ctx, tx, item.actor, event, item.employee, item.reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func nextDirectoryCode(ctx context.Context, tx *sql.Tx, branchID, position string) (string, error) {
	var branchCode string
	if err := tx.QueryRowContext(ctx, `SELECT code FROM branches WHERE id=$1 AND status='Active'`, branchID).Scan(&branchCode); err != nil {
		return "", err
	}
	key := directoryCodeKey(branchCode, position)
	for range 1000 {
		var n int
		if err := tx.QueryRowContext(ctx, `INSERT INTO employee_code_sequences(sequence_key,next_value) VALUES($1,1) ON CONFLICT(sequence_key) DO UPDATE SET next_value=employee_code_sequences.next_value+1 RETURNING next_value`, key).Scan(&n); err != nil {
			return "", err
		}
		code := fmt.Sprintf("%s-%04d", key, n)
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE employee_code=$1)`, code).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
	return "", fmt.Errorf("employee code sequence exhausted for %s", key)
}

func directoryCodeKey(branchCode, position string) string {
	initials := ""
	for _, word := range strings.Fields(position) {
		if word != "" {
			initials += strings.ToUpper(string([]rune(word)[0]))
		}
	}
	if initials == "" {
		initials = "EMP"
	}
	runes := []rune(initials)
	if len(runes) > 4 {
		initials = string(runes[:4])
	}
	branchCode = strings.ToUpper(regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(branchCode, ""))
	if branchCode == "" {
		branchCode = "BR"
	}
	return branchCode + "-" + initials
}

func directoryCodePreview(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !directoryCan(a, u, "create") {
		fail(c, http.StatusForbidden, "Akses membuat employee tidak diizinkan.")
		return
	}
	branchID := strings.TrimSpace(c.Query("branchId"))
	position := strings.TrimSpace(c.Query("position"))
	if branchID == "" || position == "" {
		fail(c, http.StatusBadRequest, "Pilih cabang dan jabatan untuk melihat preview Employee ID.")
		return
	}
	var branchCode string
	if err := a.DB.QueryRowContext(c, `SELECT code FROM branches WHERE id=$1 AND status='Active'`, branchID).Scan(&branchCode); err == sql.ErrNoRows {
		fail(c, http.StatusBadRequest, "Cabang aktif tidak ditemukan.")
		return
	} else if err != nil {
		writeError(c, err)
		return
	}
	key := directoryCodeKey(branchCode, position)
	var next int
	if err := a.DB.QueryRowContext(c, `SELECT COALESCE((SELECT next_value+1 FROM employee_code_sequences WHERE sequence_key=$1),1)`, key).Scan(&next); err != nil {
		writeError(c, err)
		return
	}
	for range 1000 {
		code := fmt.Sprintf("%s-%04d", key, next)
		var exists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE employee_code=$1)`, code).Scan(&exists); err != nil {
			writeError(c, err)
			return
		}
		if !exists {
			ok(c, gin.H{"employeeCode": code})
			return
		}
		next++
	}
	fail(c, http.StatusConflict, "Preview Employee ID tidak tersedia.")
}

func lockEmployeeManagerGraph(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(719286432)`)
	return err
}

func directoryManagerCycle(ctx context.Context, tx *sql.Tx, employeeID, managerID string) (bool, error) {
	seen := map[string]struct{}{}
	current := managerID
	for current != "" {
		if current == employeeID {
			return true, nil
		}
		if _, exists := seen[current]; exists {
			return true, nil
		}
		seen[current] = struct{}{}
		var next sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT manager_id FROM employee_directory WHERE id=$1 AND employment_status='Active' AND deleted_at IS NULL`, current).Scan(&next)
		if err == sql.ErrNoRows {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if next.Valid {
			current = next.String
		} else {
			current = ""
		}
	}
	return false, nil
}

func validEmail(value string) bool {
	if value == "" {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func jsonChanged(before, after json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(before, &left) != nil || json.Unmarshal(after, &right) != nil {
		return !bytes.Equal(before, after)
	}
	l, _ := json.Marshal(left)
	r, _ := json.Marshal(right)
	return !bytes.Equal(l, r)
}

func directoryEvent(ctx context.Context, tx *sql.Tx, employeeID, actorID, action string, details any) error {
	var raw []byte
	switch value := details.(type) {
	case json.RawMessage:
		if !json.Valid(value) {
			return fmt.Errorf("invalid event detail JSON")
		}
		raw = value
	case []byte:
		if json.Valid(value) {
			raw = value
		} else {
			var err error
			raw, err = json.Marshal(string(value))
			if err != nil {
				return err
			}
		}
	default:
		var err error
		raw, err = json.Marshal(details)
		if err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO employee_directory_events(id,employee_id,actor_id,action,details) VALUES($1,$2,$3,$4,$5::jsonb)`, ksuid.New().String(), employeeID, actorID, action, string(raw))
	return err
}
func directoryAudit(ctx context.Context, tx *sql.Tx, actorID, action, employeeID, summary string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,$3,'employee',$4,$5)`, ksuid.New().String(), actorID, action, employeeID, summary)
	return err
}
func dateString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
func jsonValue(value json.RawMessage) string {
	if !json.Valid(value) {
		return "{}"
	}
	return string(value)
}

func registerEmployeeDirectoryRoutes(r *gin.RouterGroup, a *auth.Service) {
	r.GET("/directory/employees", func(c *gin.Context) { directoryList(c, a) })
	r.GET("/directory/employees/export", func(c *gin.Context) { directoryExport(c, a) })
	r.GET("/directory/employees/code-preview", func(c *gin.Context) { directoryCodePreview(c, a) })
	r.POST("/directory/employees", func(c *gin.Context) { directorySave(c, a, true) })
	r.POST("/directory/employees/import/preview", func(c *gin.Context) { directoryImport(c, a, false) })
	r.POST("/directory/employees/import", func(c *gin.Context) { directoryImport(c, a, true) })
	r.GET("/directory/employees/:id", func(c *gin.Context) { directoryDetail(c, a) })
	r.PATCH("/directory/employees/:id", func(c *gin.Context) { directorySave(c, a, false) })
	r.PATCH("/directory/employees/:id/profile-records", func(c *gin.Context) { directoryProfileRecords(c, a) })
	r.POST("/directory/employees/:id/transfer", func(c *gin.Context) { directoryTransfer(c, a) })
	r.POST("/directory/employees/:id/resign", func(c *gin.Context) { directoryResign(c, a) })
	r.DELETE("/directory/employees/:id", func(c *gin.Context) { directoryDelete(c, a) })
}
