package routes

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type peopleCase struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	RequestNumber string         `json:"requestNumber"`
	OwnerID       string         `json:"ownerId"`
	OwnerName     string         `json:"ownerName"`
	Title         string         `json:"title"`
	Status        string         `json:"status"`
	Version       int            `json:"version"`
	Details       map[string]any `json:"details"`
	SubmittedAt   time.Time      `json:"submittedAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

var nikPattern = regexp.MustCompile(`^[0-9]{16}$`)
var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
var caseKinds = map[string]bool{"loan": true, "legal": true, "referral": true}

func casePermission(kind, action string) string { return kind + "." + action }
func caseAllowed(a *auth.Service, u auth.User, x peopleCase) bool {
	return (x.OwnerID == u.ID && a.Can(u, casePermission(x.Kind, "read_own"))) || a.Can(u, casePermission(x.Kind, "read_queue"))
}
func readCase(c *gin.Context, a *auth.Service, id string) (peopleCase, error) {
	var x peopleCase
	err := a.DB.QueryRowContext(c, `SELECT p.id,p.kind,p.request_number,p.owner_id,u.name,p.title,p.status,p.version,p.submitted_at,p.updated_at FROM people_cases p JOIN users u ON u.id=p.owner_id WHERE p.id=$1`, id).Scan(&x.ID, &x.Kind, &x.RequestNumber, &x.OwnerID, &x.OwnerName, &x.Title, &x.Status, &x.Version, &x.SubmittedAt, &x.UpdatedAt)
	if err == nil {
		x.Details, err = caseDetails(c, a.DB, x.Kind, id)
	}
	return x, err
}
func validDetails(kind string, d map[string]any) string {
	s := func(k string) string { v, _ := d[k].(string); return strings.TrimSpace(v) }
	required := []string{}
	switch kind {
	case "loan":
		if len(d) != 11 {
			return "Field Loan tidak dikenal atau kurang."
		}
		required = []string{"name", "nik", "position", "division", "hireDate", "purpose", "paymentPlan"}
		if !nikPattern.MatchString(s("nik")) {
			return "NIK harus 16 digit."
		}
		if hired, e := time.Parse("2006-01-02", s("hireDate")); e != nil || hired.After(time.Now()) {
			return "Tanggal masuk tidak valid."
		}
		for _, k := range []string{"monthlySalary", "amount", "tenor"} {
			v, ok := d[k].(float64)
			if !ok || v <= 0 || v != float64(int64(v)) {
				return k + " harus bilangan bulat positif."
			}
		}
		if s("paymentPlan") != "Potong Gaji Bulanan" {
			return "Rencana pembayaran tidak valid."
		}
		if d["consent"] != true {
			return "Persetujuan pernyataan wajib."
		}
	case "legal":
		if len(d) != 8 {
			return "Field Legal tidak dikenal atau kurang."
		}
		required = []string{"name", "whatsapp", "division", "email", "subject", "requestType", "description", "urgency"}
		if !phonePattern.MatchString(s("whatsapp")) {
			return "Nomor WhatsApp tidak valid."
		}
		if address, e := mail.ParseAddress(s("email")); e != nil || address.Address != s("email") {
			return "Email tidak valid."
		}
		if !map[string]bool{"Review Kontrak": true, "Pembuatan PKS": true, "Pembuatan Surat": true, "Konsultasi Hukum": true, "Perizinan / Legalitas": true, "Lainnya": true}[s("requestType")] {
			return "Jenis permintaan tidak valid."
		}
		if !map[string]bool{"High": true, "Medium": true, "Low": true}[s("urgency")] {
			return "Urgensi tidak valid."
		}
	case "referral":
		if len(d) != 3 && len(d) != 4 {
			return "Field Referral tidak dikenal."
		}
		required = []string{"candidateName", "position", "contact"}
	default:
		return "Modul tidak dikenal."
	}
	for _, k := range required {
		if s(k) == "" || len([]rune(s(k))) > 2000 {
			return "Field " + k + " wajib dan maksimal 2000 karakter."
		}
	}
	return ""
}

type uploadedCaseFile struct {
	category, name, mime string
	data                 []byte
}

func parseCaseInput(c *gin.Context, kind string) (map[string]any, []uploadedCaseFile, string, string) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 30<<20)
	if e := c.Request.ParseMultipartForm(8 << 20); e != nil {
		return nil, nil, "", "Form atau ukuran lampiran tidak valid."
	}
	var d map[string]any
	if e := json.Unmarshal([]byte(c.PostForm("details")), &d); e != nil || d == nil {
		return nil, nil, "", "Detail request tidak valid."
	}
	if message := validDetails(kind, d); message != "" {
		return nil, nil, "", message
	}
	key := strings.TrimSpace(c.PostForm("idempotencyKey"))
	if key == "" || len(key) > 120 {
		return nil, nil, "", "Idempotency key wajib."
	}
	files := []uploadedCaseFile{}
	total := int64(0)
	counts := map[string]int{}
	for field, group := range c.Request.MultipartForm.File {
		if !strings.HasPrefix(field, "files_") {
			continue
		}
		category := strings.TrimPrefix(field, "files_")
		for _, header := range group {
			if len(header.Filename) > 240 || header.Size <= 0 {
				return nil, nil, "", "Nama atau ukuran file tidak valid."
			}
			max := int64(10 << 20)
			if kind == "referral" {
				max = 5 << 20
			}
			if kind == "loan" {
				max = 8 << 20
			}
			if header.Size > max {
				return nil, nil, "", "Ukuran file melampaui batas."
			}
			f, e := header.Open()
			if e != nil {
				return nil, nil, "", "File gagal dibaca."
			}
			data, e := io.ReadAll(io.LimitReader(f, max+1))
			f.Close()
			if e != nil || int64(len(data)) > max {
				return nil, nil, "", "File gagal dibaca atau terlalu besar."
			}
			mime := http.DetectContentType(data)
			lower := strings.ToLower(header.Filename)
			allowed := strings.HasSuffix(lower, ".pdf") && mime == "application/pdf" || kind != "loan" && (strings.HasSuffix(lower, ".doc") && mime == "application/msword" || strings.HasSuffix(lower, ".docx") && mime == "application/zip") || kind == "legal" && (strings.HasSuffix(lower, ".xls") && mime == "application/vnd.ms-excel" || strings.HasSuffix(lower, ".xlsx") && mime == "application/zip") || kind == "loan" && (strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg")) && mime == "image/jpeg" || kind == "loan" && strings.HasSuffix(lower, ".png") && mime == "image/png"
			if !allowed || kind == "loan" && category != "ktp" && category != "salary" && category != "need" || kind == "referral" && category != "cv" {
				return nil, nil, "", "Format atau isi file tidak diizinkan."
			}
			total += int64(len(data))
			counts[category]++
			files = append(files, uploadedCaseFile{category, header.Filename, mime, data})
		}
	}
	if kind == "referral" && (len(files) != 1) {
		return nil, nil, "", "Satu CV wajib diunggah."
	}
	if kind == "legal" && (len(files) > 5 || total > 25<<20) {
		return nil, nil, "", "Maksimal lima file dan 25 MiB total."
	}
	if kind == "loan" && (counts["ktp"] > 1 || counts["salary"] > 1 || counts["need"] > 1) {
		return nil, nil, "", "Masing-masing jenis lampiran Loan maksimal satu file."
	}
	return d, files, key, ""
}
func caseList(c *gin.Context, a *auth.Service, kind string) {
	u, _ := current(c)
	own := a.Can(u, casePermission(kind, "read_own"))
	queue := a.Can(u, casePermission(kind, "read_queue"))
	review := c.Query("view") == "review"
	if !own && !queue {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if review && !queue {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if !review && !own {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit := 20
	reviewCondition := ""
	if review {
		switch kind {
		case "loan":
			reviewCondition = " AND p.status IN ('Submitted','Under Review')"
		case "legal":
			reviewCondition = " AND p.status IN ('Submitted','In Review','Dalam Pembuatan')"
		case "referral":
			reviewCondition = " AND (p.status IN ('Submitted','Lolos Seleksi Berkas','Hiring in Progress') OR (p.status='Hired' AND EXISTS (SELECT 1 FROM referral_incentives ri WHERE ri.case_id=p.id AND (ri.eligibility='Pending' OR (ri.eligibility='Eligible' AND ri.payment_status='Not Paid')))))"
		}
	}
	statusCounts := map[string]int{}
	countQuery := "SELECT p.status,count(*) FROM people_cases p WHERE p.kind=$1"
	countArgs := []any{kind}
	if !review {
		countQuery += " AND p.owner_id=$2"
		countArgs = append(countArgs, u.ID)
	} else {
		countQuery += " AND p.owner_id<>$2" + reviewCondition
		countArgs = append(countArgs, u.ID)
	}
	countQuery += " GROUP BY p.status"
	countRows, countErr := a.DB.QueryContext(c, countQuery, countArgs...)
	if countErr != nil {
		writeError(c, countErr)
		return
	}
	for countRows.Next() {
		var status string
		var count int
		if err := countRows.Scan(&status, &count); err != nil {
			countRows.Close()
			writeError(c, err)
			return
		}
		statusCounts[status] = count
	}
	if err := countRows.Err(); err != nil {
		countRows.Close()
		writeError(c, err)
		return
	}
	countRows.Close()
	q := " FROM people_cases p JOIN users u ON u.id=p.owner_id WHERE p.kind=$1"
	args := []any{kind}
	if !review {
		q += fmt.Sprintf(" AND p.owner_id=$%d", len(args)+1)
		args = append(args, u.ID)
	} else {
		q += fmt.Sprintf(" AND p.owner_id<>$%d", len(args)+1) + reviewCondition
		args = append(args, u.ID)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q += fmt.Sprintf(" AND p.status=$%d", len(args)+1)
		args = append(args, status)
	}
	if search := strings.TrimSpace(c.Query("q")); search != "" {
		q += fmt.Sprintf(" AND (lower(p.request_number) LIKE $%d OR lower(p.title) LIKE $%d OR lower(u.name) LIKE $%d)", len(args)+1, len(args)+1, len(args)+1)
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	var total int
	if e := a.DB.QueryRowContext(c, "SELECT count(*)"+q, args...).Scan(&total); e != nil {
		writeError(c, e)
		return
	}
	order := " ORDER BY p.submitted_at DESC"
	if review {
		order = " ORDER BY p.submitted_at ASC"
		if kind == "legal" {
			order = " ORDER BY CASE (SELECT urgency FROM legal_case_details WHERE case_id=p.id) WHEN 'High' THEN 0 WHEN 'Medium' THEN 1 ELSE 2 END,p.submitted_at ASC"
		}
	}
	query := "SELECT p.id" + q + order + fmt.Sprintf(" LIMIT %d OFFSET %d", limit, (page-1)*limit)
	rows, e := a.DB.QueryContext(c, query, args...)
	if e != nil {
		writeError(c, e)
		return
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	if e = rows.Err(); e != nil {
		writeError(c, e)
		return
	}
	items := []peopleCase{}
	for _, id := range ids {
		x, e := readCase(c, a, id)
		if e == nil {
			if kind == "loan" {
				delete(x.Details, "nik")
			}
			if kind == "referral" {
				var eligibility, payment string
				if a.DB.QueryRowContext(c, `SELECT eligibility,payment_status FROM referral_incentives WHERE case_id=$1`, id).Scan(&eligibility, &payment) == nil {
					x.Details["incentiveStatus"] = eligibility + " / " + payment
				}
			}
			items = append(items, x)
		}
	}
	ok(c, gin.H{"items": items, "reviewer": review, "statusCounts": statusCounts, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}})
}
func caseDetail(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	x, e := readCase(c, a, id)
	if e == sql.ErrNoRows {
		fail(c, 404, "Request tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if !caseAllowed(a, u, x) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	events := []gin.H{}
	rows, e := a.DB.QueryContext(c, `SELECT e.action,COALESCE(e.from_status,''),e.to_status,e.note,e.created_at,u.name FROM people_case_events e JOIN users u ON u.id=e.actor_id WHERE e.case_id=$1 ORDER BY e.created_at`, id)
	if e != nil {
		writeError(c, e)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var action, from, to, note, actor string
		var at time.Time
		if rows.Scan(&action, &from, &to, &note, &at, &actor) == nil {
			events = append(events, gin.H{"action": action, "from": from, "to": to, "note": note, "actor": actor, "createdAt": at})
		}
	}
	files := []gin.H{}
	fr, e := a.DB.QueryContext(c, `SELECT id,category,filename,mime,size_bytes FROM people_case_files WHERE case_id=$1 ORDER BY created_at`, id)
	if e != nil {
		writeError(c, e)
		return
	}
	defer fr.Close()
	for fr.Next() {
		var fid, cat, name, mime string
		var size int64
		if fr.Scan(&fid, &cat, &name, &mime, &size) == nil {
			files = append(files, gin.H{"id": fid, "category": cat, "name": name, "mime": mime, "size": size})
		}
	}
	var incentive any
	incentiveHistory := []gin.H{}
	if x.Kind == "referral" {
		var eligibility, payment string
		var version int
		if a.DB.QueryRowContext(c, `SELECT eligibility,payment_status,version FROM referral_incentives WHERE case_id=$1`, id).Scan(&eligibility, &payment, &version) == nil {
			incentive = gin.H{"eligibility": eligibility, "paymentStatus": payment, "version": version}
		}
		ir, err := a.DB.QueryContext(c, `SELECT e.from_eligibility,e.to_eligibility,e.from_payment,e.to_payment,e.note,e.created_at,u.name FROM referral_incentive_events e JOIN users u ON u.id=e.actor_id WHERE e.case_id=$1 ORDER BY e.created_at`, id)
		if err != nil {
			writeError(c, err)
			return
		}
		defer ir.Close()
		for ir.Next() {
			var fe, te, fp, tp, note, actor string
			var at time.Time
			if ir.Scan(&fe, &te, &fp, &tp, &note, &at, &actor) == nil {
				incentiveHistory = append(incentiveHistory, gin.H{"fromEligibility": fe, "toEligibility": te, "fromPayment": fp, "toPayment": tp, "note": note, "actor": actor, "createdAt": at})
			}
		}
	}
	ok(c, gin.H{"request": x, "history": events, "files": files, "incentive": incentive, "incentiveHistory": incentiveHistory, "reviewer": a.Can(u, casePermission(x.Kind, "review")) && u.ID != x.OwnerID})
}
func createCase(c *gin.Context, a *auth.Service, kind string) {
	u, _ := current(c)
	if !a.Can(u, casePermission(kind, "create")) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	d, files, key, message := parseCaseInput(c, kind)
	if message != "" {
		fail(c, 400, message)
		return
	}
	title := ""
	switch kind {
	case "loan":
		title = d["purpose"].(string)
	case "legal":
		title = d["subject"].(string)
	case "referral":
		title = d["candidateName"].(string)
	}
	if kind == "loan" {
		d["consentedBy"] = u.ID
	}
	id := ksuid.New().String()
	number := strings.ToUpper(kind) + "-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:6])
	status := "Submitted"
	tx, e := a.DB.BeginTx(c, nil)
	if e != nil {
		writeError(c, e)
		return
	}
	defer tx.Rollback()
	var existing string
	if tx.QueryRowContext(c, `SELECT id FROM people_cases WHERE owner_id=$1 AND kind=$2 AND idempotency_key=$3`, u.ID, kind, key).Scan(&existing) == nil {
		tx.Rollback()
		caseDetail(c, a, existing)
		return
	}
	var inserted string
	e = tx.QueryRowContext(c, `INSERT INTO people_cases(id,kind,request_number,owner_id,title,status,idempotency_key) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(owner_id,kind,idempotency_key) DO NOTHING RETURNING id`, id, kind, number, u.ID, title, status, key).Scan(&inserted)
	if e == sql.ErrNoRows {
		tx.Rollback()
		if a.DB.QueryRowContext(c, `SELECT id FROM people_cases WHERE owner_id=$1 AND kind=$2 AND idempotency_key=$3`, u.ID, kind, key).Scan(&existing) == nil {
			caseDetail(c, a, existing)
			return
		}
		fail(c, 409, "Submit sedang diproses; coba lagi.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if e = saveCaseDetails(c, tx, kind, id, d, false); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO people_case_events(id,case_id,actor_id,action,to_status) VALUES($1,$2,$3,'submitted','Submitted')`, ksuid.New().String(), id, u.ID); e != nil {
		writeError(c, e)
		return
	}
	for _, f := range files {
		if _, e = tx.ExecContext(c, `INSERT INTO people_case_files(id,case_id,category,filename,mime,size_bytes,content,uploader_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, ksuid.New().String(), id, f.category, f.name, f.mime, len(f.data), f.data, u.ID); e != nil {
			writeError(c, e)
			return
		}
	}
	if kind == "referral" {
		if _, e = tx.ExecContext(c, `INSERT INTO referral_incentives(case_id) VALUES($1)`, id); e != nil {
			writeError(c, e)
			return
		}
	}
	if _, e = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||u.id),u.id,$2,$3,$4,$5 FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id
 WHERE u.status='Active' AND p.permission_key=$6 GROUP BY u.id`, id, kind+"_new", "Request baru perlu direview", u.Name+" mengajukan "+caseKindName(kind)+" "+number+" untuk "+title+". Mohon ditinjau.", caseHref(kind, id)+"?view=review", casePermission(kind, "review")); e != nil {
		writeError(c, e)
		return
	}
	if e = tx.Commit(); e != nil {
		writeError(c, e)
		return
	}
	broadcastNotification()
	caseDetail(c, a, id)
}
func caseFile(c *gin.Context, a *auth.Service, id, fileID string) {
	u, _ := current(c)
	x, e := readCase(c, a, id)
	if e == sql.ErrNoRows {
		fail(c, 404, "Request tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if !caseAllowed(a, u, x) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var name, mime string
	var data []byte
	e = a.DB.QueryRowContext(c, `SELECT filename,mime,content FROM people_case_files WHERE id=$1 AND case_id=$2`, fileID, id).Scan(&name, &mime, &data)
	if e == sql.ErrNoRows {
		fail(c, 404, "File tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", strings.ReplaceAll(name, "\"", "")))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, mime, data)
}
func caseUpload(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	x, e := readCase(c, a, id)
	if e == sql.ErrNoRows {
		fail(c, 404, "Request tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	reviewer := a.Can(u, casePermission(x.Kind, "review")) && u.ID != x.OwnerID
	allowed := x.Kind == "loan" && x.OwnerID == u.ID && x.Status == "Need Revision" || x.Kind == "legal" && x.OwnerID == u.ID && x.Status == "Menunggu Info" || x.Kind == "legal" && reviewer && x.Status == "Dalam Pembuatan"
	if !allowed {
		fail(c, 403, "Upload tidak diizinkan pada status ini.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 30<<20)
	if e = c.Request.ParseMultipartForm(8 << 20); e != nil {
		fail(c, 400, "Upload tidak valid.")
		return
	}
	category := "supplement"
	if reviewer {
		category = "result"
	}
	headers := c.Request.MultipartForm.File["file"]
	if len(headers) != 1 {
		fail(c, 400, "Pilih satu file.")
		return
	}
	h := headers[0]
	max := int64(10 << 20)
	if x.Kind == "loan" {
		max = 8 << 20
	}
	if h.Size <= 0 || h.Size > max {
		fail(c, 400, "Ukuran file tidak valid.")
		return
	}
	f, e := h.Open()
	if e != nil {
		fail(c, 400, "File tidak dapat dibaca.")
		return
	}
	data, e := io.ReadAll(io.LimitReader(f, max+1))
	f.Close()
	if e != nil || int64(len(data)) > max {
		fail(c, 400, "File terlalu besar.")
		return
	}
	mime := http.DetectContentType(data)
	name := strings.ToLower(h.Filename)
	valid := strings.HasSuffix(name, ".pdf") && mime == "application/pdf" || x.Kind == "legal" && (strings.HasSuffix(name, ".doc") && mime == "application/msword" || strings.HasSuffix(name, ".docx") && mime == "application/zip" || strings.HasSuffix(name, ".xls") && mime == "application/vnd.ms-excel" || strings.HasSuffix(name, ".xlsx") && mime == "application/zip") || x.Kind == "loan" && ((strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".jpeg")) && mime == "image/jpeg" || strings.HasSuffix(name, ".png") && mime == "image/png")
	if !valid {
		fail(c, 400, "Format atau isi file tidak diizinkan.")
		return
	}
	var count int
	var total int64
	if x.Kind == "legal" {
		if e = a.DB.QueryRowContext(c, `SELECT count(*),COALESCE(sum(size_bytes),0) FROM people_case_files WHERE case_id=$1`, id).Scan(&count, &total); e != nil {
			writeError(c, e)
			return
		}
		if count >= 5 || total+int64(len(data)) > 25<<20 {
			fail(c, 400, "Batas lampiran Legal terlampaui.")
			return
		}
	}
	if _, e = a.DB.ExecContext(c, `INSERT INTO people_case_files(id,case_id,category,filename,mime,size_bytes,content,uploader_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, ksuid.New().String(), id, category, h.Filename, mime, len(data), data, u.ID); e != nil {
		writeError(c, e)
		return
	}
	caseDetail(c, a, id)
}
func nextCaseStatus(kind, current, action string) string {
	switch kind {
	case "loan":
		if current == "Submitted" && action == "start-review" {
			return "Under Review"
		}
		if current == "Under Review" {
			return map[string]string{"approve": "Approved", "reject": "Rejected", "request-revision": "Need Revision"}[action]
		}
		if current == "Need Revision" && action == "resubmit" {
			return "Submitted"
		}
	case "legal":
		if current == "Submitted" && action == "start-review" {
			return "In Review"
		}
		if current == "In Review" {
			return map[string]string{"request-info": "Menunggu Info", "start-production": "Dalam Pembuatan"}[action]
		}
		if current == "Menunggu Info" && action == "respond" {
			return "In Review"
		}
		if current == "Dalam Pembuatan" && action == "done" {
			return "Done"
		}
	case "referral":
		if action == "not-selected" && current != "Hired" && current != "Not Selected" {
			return "Not Selected"
		}
		return map[string]map[string]string{"Submitted": {"screened": "Lolos Seleksi Berkas"}, "Lolos Seleksi Berkas": {"hiring": "Hiring in Progress"}, "Hiring in Progress": {"hired": "Hired"}}[current][action]
	}
	return ""
}
func caseAction(c *gin.Context, a *auth.Service, id, action string) {
	u, _ := current(c)
	var p struct {
		Note    string         `json:"note"`
		Version int            `json:"version"`
		Details map[string]any `json:"details"`
	}
	if !bind(c, &p) {
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	tx, e := a.DB.BeginTx(c, nil)
	if e != nil {
		writeError(c, e)
		return
	}
	defer tx.Rollback()
	var kind, owner, status, title string
	var version int
	e = tx.QueryRowContext(c, `SELECT kind,owner_id,status,title,version FROM people_cases WHERE id=$1 FOR UPDATE`, id).Scan(&kind, &owner, &status, &title, &version)
	if e == sql.ErrNoRows {
		fail(c, 404, "Request tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	isOwner := u.ID == owner
	ownerAction := kind == "loan" && action == "resubmit" || kind == "legal" && action == "respond"
	if ownerAction {
		if !isOwner || !a.Can(u, casePermission(kind, "create")) {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
	} else if isOwner || !a.Can(u, casePermission(kind, "review")) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	next := nextCaseStatus(kind, status, action)
	if next == "" {
		fail(c, 409, "Transisi tidak tersedia.")
		return
	}
	if p.Version != version {
		fail(c, 409, "Request berubah; muat ulang detail.")
		return
	}
	if (action == "reject" || action == "request-revision" || action == "request-info" || action == "respond" || action == "not-selected") && p.Note == "" {
		fail(c, 400, "Catatan wajib diisi.")
		return
	}
	if action == "resubmit" {
		for _, key := range []string{"tenureMonths", "consentVersion", "consentedAt", "consentedBy"} {
			delete(p.Details, key)
		}
		if message := validDetails(kind, p.Details); message != "" {
			fail(c, 400, message)
			return
		}
		if e = saveCaseDetails(c, tx, kind, id, p.Details, true); e != nil {
			writeError(c, e)
			return
		}
	}
	if action == "respond" {
		if e = saveCaseDetails(c, tx, kind, id, nil, true); e != nil {
			writeError(c, e)
			return
		}
	}
	if _, e = tx.ExecContext(c, `UPDATE people_cases SET status=$2,version=version+1,updated_at=now() WHERE id=$1`, id, next); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO people_case_events(id,case_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, action, status, next, p.Note); e != nil {
		writeError(c, e)
		return
	}
	if !isOwner {
		_, e = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,$3,$4,$5,$6)`, ksuid.New().String(), owner, kind+"_update", "Request diperbarui", notificationBody(caseKindName(kind), title, next, u.Name, p.Note), caseHref(kind, id))
		if e != nil {
			writeError(c, e)
			return
		}
	} else {
		if _, e = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||u.id||$2),u.id,$3,$4,$5,$6 FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id
 WHERE u.status='Active' AND p.permission_key=$7 GROUP BY u.id`, id, action, kind+"_response", "Request diperbarui oleh pemohon", notificationBody(caseKindName(kind), title, next, u.Name, p.Note), caseHref(kind, id)+"?view=review", casePermission(kind, "review")); e != nil {
			writeError(c, e)
			return
		}
	}
	if e = tx.Commit(); e != nil {
		writeError(c, e)
		return
	}
	broadcastNotification()
	caseDetail(c, a, id)
}
func caseHref(kind, id string) string {
	if kind == "referral" {
		return "/my-referrals/" + id
	}
	return "/services/" + kind + "/" + id
}
func incentiveAction(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "referral.review") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Eligibility   string `json:"eligibility"`
		PaymentStatus string `json:"paymentStatus"`
		Version       int    `json:"version"`
		Note          string `json:"note"`
	}
	if !bind(c, &p) {
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	if p.Note == "" || !map[string]bool{"Pending": true, "Eligible": true, "Ineligible": true}[p.Eligibility] || !map[string]bool{"Not Paid": true, "Paid": true}[p.PaymentStatus] || p.PaymentStatus == "Paid" && p.Eligibility != "Eligible" {
		fail(c, 400, "Status dan catatan insentif tidak valid.")
		return
	}
	tx, e := a.DB.BeginTx(c, nil)
	if e != nil {
		writeError(c, e)
		return
	}
	defer tx.Rollback()
	var owner, kind, status, title, fromE, fromP string
	var version int
	e = tx.QueryRowContext(c, `SELECT kind,owner_id,status,title FROM people_cases WHERE id=$1 FOR UPDATE`, id).Scan(&kind, &owner, &status, &title)
	if e == sql.ErrNoRows {
		fail(c, 404, "Referral tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if kind != "referral" || status != "Hired" || owner == u.ID {
		fail(c, 409, "Insentif hanya untuk referral Hired yang direview pihak lain.")
		return
	}
	e = tx.QueryRowContext(c, `SELECT eligibility,payment_status,version FROM referral_incentives WHERE case_id=$1 FOR UPDATE`, id).Scan(&fromE, &fromP, &version)
	if e != nil {
		writeError(c, e)
		return
	}
	if version != p.Version {
		fail(c, 409, "Status insentif berubah; muat ulang.")
		return
	}
	if fromP == "Paid" {
		fail(c, 409, "Insentif yang sudah Paid tidak dapat diubah.")
		return
	}
	if p.PaymentStatus == "Paid" && fromE != "Eligible" {
		fail(c, 409, "Kelayakan harus dicatat Eligible sebelum Paid.")
		return
	}
	if _, e = tx.ExecContext(c, `UPDATE referral_incentives SET eligibility=$2,payment_status=$3,version=version+1,updated_at=now() WHERE case_id=$1`, id, p.Eligibility, p.PaymentStatus); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO referral_incentive_events(id,case_id,actor_id,from_eligibility,to_eligibility,from_payment,to_payment,note) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, ksuid.New().String(), id, u.ID, fromE, p.Eligibility, fromP, p.PaymentStatus, p.Note); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'referral_incentive','Status insentif diperbarui',$3,$4)`, ksuid.New().String(), owner, fmt.Sprintf("Insentif referral %q diperbarui oleh %s: kelayakan %s, pembayaran %s. Catatan: %s", title, u.Name, p.Eligibility, p.PaymentStatus, p.Note), caseHref("referral", id)); e != nil {
		writeError(c, e)
		return
	}
	if e = tx.Commit(); e != nil {
		writeError(c, e)
		return
	}
	broadcastNotification()
	caseDetail(c, a, id)
}
func registerPeopleCaseRoutes(r *gin.RouterGroup, a *auth.Service) {
	for _, kind := range []string{"loan", "legal", "referral"} {
		k := kind
		base := "/" + k + "/requests"
		r.GET(base, func(c *gin.Context) { caseList(c, a, k) })
		r.POST(base, func(c *gin.Context) { createCase(c, a, k) })
		r.GET(base+"/:id", func(c *gin.Context) { caseDetail(c, a, c.Param("id")) })
		r.GET(base+"/:id/files/:fileId", func(c *gin.Context) { caseFile(c, a, c.Param("id"), c.Param("fileId")) })
		r.POST(base+"/:id/files", func(c *gin.Context) { caseUpload(c, a, c.Param("id")) })
		r.POST(base+"/:id/actions/:action", func(c *gin.Context) { caseAction(c, a, c.Param("id"), c.Param("action")) })
	}
	r.POST("/referral/requests/:id/incentive", func(c *gin.Context) { incentiveAction(c, a, c.Param("id")) })
	_ = strconv.Itoa
	_ = caseKinds
}
