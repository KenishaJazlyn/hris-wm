package routes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type directoryImportRow struct {
	FirstName           string `json:"firstName"`
	LastName            string `json:"lastName"`
	Email               string `json:"email"`
	PersonalEmail       string `json:"personalEmail"`
	Phone               string `json:"phone"`
	BirthPlace          string `json:"birthPlace"`
	Birthday            string `json:"birthday"`
	Gender              string `json:"gender"`
	Religion            string `json:"religion"`
	MaritalStatus       string `json:"maritalStatus"`
	BloodType           string `json:"bloodType"`
	NIK                 string `json:"nik"`
	KTPProvince         string `json:"ktpProvince"`
	KTPRegency          string `json:"ktpRegency"`
	KTPDistrict         string `json:"ktpDistrict"`
	KTPVillage          string `json:"ktpVillage"`
	KTPStreet           string `json:"ktpStreet"`
	KTPPostal           string `json:"ktpPostal"`
	DomicileProvince    string `json:"domicileProvince"`
	DomicileRegency     string `json:"domicileRegency"`
	DomicileDistrict    string `json:"domicileDistrict"`
	DomicileVillage     string `json:"domicileVillage"`
	DomicileStreet      string `json:"domicileStreet"`
	DomicilePostal      string `json:"domicilePostal"`
	Department          string `json:"department"`
	Position            string `json:"position"`
	BranchName          string `json:"branchName"`
	EmploymentType      string `json:"employmentType"`
	JoinDate            string `json:"joinDate"`
	ContractEnd         string `json:"contractEnd"`
	BankName            string `json:"bankName"`
	BankAccountNumber   string `json:"bankAccountNumber"`
	BankAccountHolder   string `json:"bankAccountHolder"`
	NPWP                string `json:"npwp"`
	PTKPStatus          string `json:"ptkpStatus"`
	BPJSKesehatan       string `json:"bpjsKesehatan"`
	BPJSKetenagakerjaan string `json:"bpjsKetenagakerjaan"`
}

func resolveImportBranch(branches map[string][]string, name string) (string, string) {
	match := branches[strings.ToLower(strings.TrimSpace(name))]
	switch len(match) {
	case 0:
		return "", "Nama cabang tidak cocok dengan cabang aktif."
	case 1:
		return match[0], ""
	default:
		return "", "Nama cabang cocok ke beberapa cabang aktif. Minta admin membedakan nama cabang terlebih dahulu."
	}
}

func directoryImport(c *gin.Context, a *auth.Service, commit bool) {
	if c.Request.ContentLength > 2_000_000 {
		fail(c, http.StatusRequestEntityTooLarge, "Payload impor maksimal 2 MB.")
		return
	}
	if !strings.Contains(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
		fail(c, http.StatusUnsupportedMediaType, "Payload impor harus JSON dari file Excel atau CSV yang valid.")
		return
	}
	u, _ := current(c)
	if !directoryCan(a, u, "import") || !directoryCan(a, u, "create") || !directoryCan(a, u, "view_personal") || !directoryCan(a, u, "view_identity") || !directoryCan(a, u, "view_payroll") {
		fail(c, 403, "Akses impor dan data karyawan tidak diizinkan.")
		return
	}
	var payload struct {
		Rows []directoryImportRow `json:"rows"`
	}
	if !bind(c, &payload) {
		return
	}
	if len(payload.Rows) == 0 || len(payload.Rows) > 200 {
		fail(c, 400, "Impor harus berisi 1 sampai 200 karyawan.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	// Serialise bulk confirmations so a second import cannot pass the same duplicate check.
	if commit {
		if _, err = tx.ExecContext(c, `SELECT pg_advisory_xact_lock(174332,1)`); err != nil {
			writeError(c, err)
			return
		}
	}
	issues := make([]gin.H, 0)
	seenEmail, seenNIK, seenName := map[string]int{}, map[string]int{}, map[string]int{}
	branches := map[string][]string{}
	resolvedBranchIDs := make([]string, len(payload.Rows))
	brows, err := tx.QueryContext(c, `SELECT id,name FROM branches WHERE status='Active'`)
	if err != nil {
		writeError(c, err)
		return
	}
	for brows.Next() {
		var id, name string
		if err = brows.Scan(&id, &name); err != nil {
			brows.Close()
			writeError(c, err)
			return
		}
		key := strings.ToLower(strings.TrimSpace(name))
		branches[key] = append(branches[key], id)
	}
	if err = brows.Err(); err != nil {
		brows.Close()
		writeError(c, err)
		return
	}
	brows.Close()
	add := func(row int, field, message, severity string) {
		issues = append(issues, gin.H{"row": row, "field": field, "message": message, "severity": severity})
	}
	dateOK := func(value string) bool { _, err := time.Parse("2006-01-02", value); return err == nil }
	for i := range payload.Rows {
		r := &payload.Rows[i]
		n := i + 1
		r.FirstName = strings.TrimSpace(r.FirstName)
		r.LastName = strings.TrimSpace(r.LastName)
		r.Email = strings.TrimSpace(r.Email)
		r.NIK = strings.TrimSpace(r.NIK)
		name := strings.TrimSpace(r.FirstName + " " + r.LastName)
		for _, v := range []struct{ field, value string }{{"firstName", r.FirstName}, {"lastName", r.LastName}, {"phone", r.Phone}, {"birthPlace", r.BirthPlace}, {"gender", r.Gender}, {"ktpProvince", r.KTPProvince}, {"ktpRegency", r.KTPRegency}, {"ktpDistrict", r.KTPDistrict}, {"ktpVillage", r.KTPVillage}, {"ktpStreet", r.KTPStreet}, {"department", r.Department}, {"position", r.Position}} {
			if strings.TrimSpace(v.value) == "" {
				add(n, v.field, "Wajib diisi.", "error")
			}
		}
		if len(name) > 160 {
			add(n, "firstName", "Nama maksimal 160 karakter.", "error")
		}
		if !validEmail(r.Email) {
			add(n, "email", "Email perusahaan tidak valid.", "error")
		}
		if !validEmail(strings.TrimSpace(r.PersonalEmail)) {
			add(n, "personalEmail", "Email pribadi tidak valid.", "error")
		}
		if !regexp.MustCompile(`^\d{16}$`).MatchString(r.NIK) {
			add(n, "nik", "NIK harus 16 digit.", "error")
		}
		if !regexp.MustCompile(`^\d{5}$`).MatchString(r.KTPPostal) {
			add(n, "ktpPostal", "Kode pos harus 5 digit.", "error")
		}
		if !dateOK(r.Birthday) {
			add(n, "birthday", "Tanggal lahir harus YYYY-MM-DD.", "error")
		}
		if !dateOK(r.JoinDate) {
			add(n, "joinDate", "Tanggal bergabung harus YYYY-MM-DD.", "error")
		}
		if r.EmploymentType != "Permanent" && r.EmploymentType != "Contract" && r.EmploymentType != "Intern" {
			add(n, "employmentType", "Pilih Permanent, Contract, atau Intern.", "error")
		}
		if r.EmploymentType != "Permanent" && (!dateOK(r.ContractEnd) || r.ContractEnd < r.JoinDate) {
			add(n, "contractEnd", "Akhir kontrak wajib dan harus sesudah tanggal bergabung.", "error")
		}
		if r.ContractEnd != "" && !dateOK(r.ContractEnd) {
			add(n, "contractEnd", "Tanggal akhir kontrak harus YYYY-MM-DD.", "error")
		}
		branchID, branchIssue := resolveImportBranch(branches, r.BranchName)
		resolvedBranchIDs[i] = branchID
		if branchIssue != "" {
			add(n, "branchName", branchIssue, "error")
		}
		if key := strings.ToLower(r.Email); key != "" {
			if first := seenEmail[key]; first > 0 {
				add(n, "email", fmt.Sprintf("Sama dengan baris %d.", first), "error")
			} else {
				seenEmail[key] = n
			}
		}
		if r.NIK != "" {
			if first := seenNIK[r.NIK]; first > 0 {
				add(n, "nik", fmt.Sprintf("Sama dengan baris %d.", first), "error")
			} else {
				seenNIK[r.NIK] = n
			}
		}
		if key := strings.ToLower(name); key != "" {
			if first := seenName[key]; first > 0 {
				add(n, "fullName", fmt.Sprintf("Nama sama dengan baris %d; periksa apakah orang yang sama.", first), "warning")
			} else {
				seenName[key] = n
			}
		}
		var dbEmail, dbNIK, dbName bool
		if err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE lower(email)=lower($1) AND deleted_at IS NULL), EXISTS(SELECT 1 FROM employee_directory WHERE identity->>'nik'=$2 AND deleted_at IS NULL), EXISTS(SELECT 1 FROM employee_directory WHERE lower(full_name)=lower($3) AND deleted_at IS NULL)`, r.Email, r.NIK, name).Scan(&dbEmail, &dbNIK, &dbName); err != nil {
			writeError(c, err)
			return
		}
		if dbEmail {
			add(n, "email", "Email perusahaan sudah ada di database.", "error")
		}
		if dbNIK {
			add(n, "nik", "NIK sudah ada di database.", "error")
		}
		if dbName {
			add(n, "fullName", "Nama sama dengan karyawan di database; periksa apakah orang yang sama.", "warning")
		}
	}
	invalid := 0
	for _, issue := range issues {
		if issue["severity"] == "error" {
			invalid++
		}
	}
	rowErrors := map[int]bool{}
	for _, issue := range issues {
		if issue["severity"] == "error" || issue["severity"] == "warning" {
			if row, ok := issue["row"].(int); ok {
				rowErrors[row-1] = true
			}
		}
	}
	validRows := len(payload.Rows) - len(rowErrors)
	if !commit {
		ok(c, gin.H{"issues": issues, "count": len(payload.Rows), "valid": invalid == 0 && len(rowErrors) == 0, "validRows": validRows, "invalidRows": len(rowErrors), "created": 0})
		return
	}
	created := make([]gin.H, 0, validRows)
	failed := make([]gin.H, 0)
	for i, r := range payload.Rows {
		if rowErrors[i] {
			failed = append(failed, gin.H{"row": i + 1, "status": "invalid"})
			continue
		}
		rowTx, txErr := a.DB.BeginTx(c, nil)
		if txErr != nil {
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Tidak dapat memulai penyimpanan baris."})
			continue
		}
		id := "emp-" + ksuid.New().String()
		branchID := resolvedBranchIDs[i]
		code, codeErr := nextDirectoryCode(c, rowTx, branchID, r.Position)
		if codeErr != nil {
			_ = rowTx.Rollback()
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Gagal membuat employee ID."})
			continue
		}
		personal, _ := json.Marshal(gin.H{
			"firstName": r.FirstName, "lastName": r.LastName, "phone": r.Phone,
			"personalEmail": r.PersonalEmail, "birthPlace": r.BirthPlace, "birthday": r.Birthday,
			"gender": r.Gender, "religion": r.Religion, "maritalStatus": r.MaritalStatus, "bloodType": r.BloodType,
		})
		hasDomicile := r.DomicileProvince != "" || r.DomicileRegency != "" || r.DomicileDistrict != "" || r.DomicileVillage != "" || r.DomicileStreet != "" || r.DomicilePostal != ""
		identity, _ := json.Marshal(gin.H{
			"nik": r.NIK, "ktpProvince": r.KTPProvince, "ktpRegency": r.KTPRegency,
			"ktpDistrict": r.KTPDistrict, "ktpVillage": r.KTPVillage, "ktpStreet": r.KTPStreet, "ktpPostal": r.KTPPostal,
			"domicileSame": !hasDomicile, "domicileProvince": r.DomicileProvince, "domicileRegency": r.DomicileRegency,
			"domicileDistrict": r.DomicileDistrict, "domicileVillage": r.DomicileVillage, "domicileStreet": r.DomicileStreet, "domicilePostal": r.DomicilePostal,
		})
		payroll, _ := json.Marshal(gin.H{
			"bankName": r.BankName, "bankAccountNumber": r.BankAccountNumber, "bankAccountHolder": r.BankAccountHolder,
			"npwp": r.NPWP, "ptkpStatus": r.PTKPStatus, "bpjsKesehatan": r.BPJSKesehatan, "bpjsKetenagakerjaan": r.BPJSKetenagakerjaan,
		})
		_, err = rowTx.ExecContext(c, `INSERT INTO employee_directory(id,employee_code,full_name,email,department,branch_id,position,employment_type,employment_status,join_date,contract_end,personal,identity,payroll) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'Active',$9::date,NULLIF($10,'')::date,$11::jsonb,$12::jsonb,$13::jsonb)`, id, code, r.FirstName+" "+r.LastName, r.Email, r.Department, branchID, r.Position, r.EmploymentType, r.JoinDate, r.ContractEnd, string(personal), string(identity), string(payroll))
		if err != nil {
			_ = rowTx.Rollback()
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Gagal menyimpan employee; periksa kemungkinan data duplikat."})
			continue
		}
		if err = directoryEvent(c, rowTx, id, u.ID, "employee.created", gin.H{"employeeCode": code, "source": "csv_import"}); err != nil {
			_ = rowTx.Rollback()
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Gagal menyimpan audit employee."})
			continue
		}
		if err = directoryAudit(c, rowTx, u.ID, "employee.created", id, "Employee bulk import"); err != nil {
			_ = rowTx.Rollback()
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Gagal menyimpan audit employee."})
			continue
		}
		if err = rowTx.Commit(); err != nil {
			failed = append(failed, gin.H{"row": i + 1, "status": "failed", "message": "Commit gagal; muat ulang direktori sebelum retry."})
			continue
		}
		created = append(created, gin.H{"id": id, "employeeCode": code})
	}
	_ = tx.Rollback()
	for _, item := range failed {
		if row, ok := item["row"].(int); ok {
			issues = append(issues, gin.H{"row": row, "field": "commit", "message": item["message"], "severity": "error"})
		}
	}
	ok(c, gin.H{"issues": issues, "count": len(payload.Rows), "valid": len(failed) == 0 && len(rowErrors) == 0, "validRows": validRows, "invalidRows": len(rowErrors), "created": len(created), "items": created, "failed": failed})
}
