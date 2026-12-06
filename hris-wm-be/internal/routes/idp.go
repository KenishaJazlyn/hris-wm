package routes

import (
	"database/sql"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type idpRequest struct {
	Phone             string     `json:"phone"`
	Email             string     `json:"email"`
	Position          string     `json:"position"`
	Division          string     `json:"division"`
	ID                string     `json:"id"`
	RequestNumber     string     `json:"requestNumber"`
	OwnerID           string     `json:"ownerId"`
	OwnerName         string     `json:"ownerName"`
	Title             string     `json:"title"`
	Provider          string     `json:"provider"`
	TrainingDate      string     `json:"trainingDate"`
	TrainingURL       string     `json:"trainingUrl"`
	Purpose           string     `json:"purpose"`
	TrainingCost      float64    `json:"trainingCost"`
	TransportCost     float64    `json:"transportCost"`
	AccommodationCost float64    `json:"accommodationCost"`
	TotalCost         float64    `json:"totalCost"`
	Status            string     `json:"status"`
	Note              string     `json:"note"`
	Version           int        `json:"version"`
	SubmittedAt       *time.Time `json:"submittedAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}
type idpPayload struct {
	Phone             string  `json:"phone"`
	Email             string  `json:"email"`
	Position          string  `json:"position"`
	Division          string  `json:"division"`
	Title             string  `json:"title"`
	Provider          string  `json:"provider"`
	TrainingDate      string  `json:"trainingDate"`
	TrainingURL       string  `json:"trainingUrl"`
	Purpose           string  `json:"purpose"`
	IdempotencyKey    string  `json:"idempotencyKey"`
	TrainingCost      float64 `json:"trainingCost"`
	TransportCost     float64 `json:"transportCost"`
	AccommodationCost float64 `json:"accommodationCost"`
}

var idpPhonePattern = regexp.MustCompile(`^\+?[0-9]{10,15}$`)

func validateIDP(p idpPayload, complete bool) string {
	p.Phone = strings.TrimSpace(p.Phone)
	p.Email = strings.TrimSpace(p.Email)
	if p.Phone != "" && !idpPhonePattern.MatchString(p.Phone) {
		return "Nomor telepon harus 10–15 digit (boleh diawali +)."
	}
	if p.Email != "" {
		address, e := mail.ParseAddress(p.Email)
		if e != nil || address.Address != p.Email {
			return "Email aktif tidak valid."
		}
	}
	for _, v := range []struct {
		name, value string
		max         int
	}{{"Posisi", p.Position, 120}, {"Divisi", p.Division, 120}, {"Training yang diajukan", p.Title, 200}, {"Penyelenggara", p.Provider, 160}, {"Tujuan pengembangan", p.Purpose, 2000}} {
		if len([]rune(strings.TrimSpace(v.value))) > v.max {
			return fmt.Sprintf("%s maksimal %d karakter.", v.name, v.max)
		}
	}
	if p.TrainingCost < 0 || p.TransportCost < 0 || p.AccommodationCost < 0 {
		return "Biaya tidak boleh negatif."
	}
	for _, v := range []struct {
		name   string
		amount float64
	}{{"Biaya training", p.TrainingCost}, {"Biaya transportasi", p.TransportCost}, {"Biaya akomodasi", p.AccommodationCost}} {
		if v.amount > 0 && v.amount < 1000 {
			return v.name + " minimal Rp 1.000 bila diisi."
		}
		if v.amount != float64(int64(v.amount)) {
			return v.name + " harus dalam rupiah tanpa pecahan."
		}
	}
	if p.TrainingDate != "" {
		if _, e := time.Parse("2006-01-02", p.TrainingDate); e != nil {
			return "Tanggal training tidak valid."
		}
	}
	if p.TrainingURL != "" {
		v, e := url.ParseRequestURI(p.TrainingURL)
		if e != nil || (v.Scheme != "http" && v.Scheme != "https") || v.Host == "" {
			return "Link training harus diawali http:// atau https://."
		}
	}
	if complete {
		if p.Phone == "" || p.Email == "" || strings.TrimSpace(p.Position) == "" || strings.TrimSpace(p.Division) == "" || strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Purpose) == "" || p.TrainingDate == "" {
			return "Lengkapi semua field wajib sebelum submit."
		}
	}
	return ""
}

func scanIDP(c *gin.Context, a *auth.Service, id string) (idpRequest, error) {
	var x idpRequest
	err := a.DB.QueryRowContext(c, `SELECT r.id,r.request_number,r.owner_id,u.name,r.title,r.provider,COALESCE(r.training_date::text,''),r.training_url,r.purpose,r.training_cost,r.transport_cost,r.accommodation_cost,r.total_cost,r.status,r.note,r.version,r.submitted_at,r.updated_at,r.phone,r.email,r.position,r.division FROM idp_requests r JOIN users u ON u.id=r.owner_id WHERE r.id=$1`, id).Scan(&x.ID, &x.RequestNumber, &x.OwnerID, &x.OwnerName, &x.Title, &x.Provider, &x.TrainingDate, &x.TrainingURL, &x.Purpose, &x.TrainingCost, &x.TransportCost, &x.AccommodationCost, &x.TotalCost, &x.Status, &x.Note, &x.Version, &x.SubmittedAt, &x.UpdatedAt, &x.Phone, &x.Email, &x.Position, &x.Division)
	return x, err
}
func idpAllowed(a *auth.Service, u auth.User, x idpRequest) bool {
	return (x.OwnerID == u.ID && a.Can(u, "idp.read_own")) || a.Can(u, "idp.read_queue")
}
func listIDP(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	review := c.Query("view") == "review" || c.Query("view") == "" && a.Can(u, "idp.read_queue")
	if review && !a.Can(u, "idp.read_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if !review && !a.Can(u, "idp.read_own") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	where := "status <> 'Draft'"
	args := []any{}
	if !review {
		where += " AND owner_id=$1"
		args = append(args, u.ID)
	} else {
		where += " AND owner_id<>$1"
		args = append(args, u.ID)
	}
	rows, err := a.DB.QueryContext(c, `SELECT id FROM idp_requests WHERE `+where+` ORDER BY submitted_at DESC`, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []idpRequest{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			if x, e := scanIDP(c, a, id); e == nil {
				items = append(items, x)
			}
		}
	}
	ok(c, gin.H{"items": items, "reviewer": review})
}
func createIDP(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "idp.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p idpPayload
	if !bind(c, &p) {
		return
	}
	if message := validateIDP(p, true); message != "" {
		fail(c, 400, message)
		return
	}
	p.Title = strings.TrimSpace(p.Title)
	p.Provider = strings.TrimSpace(p.Provider)
	p.TrainingDate = strings.TrimSpace(p.TrainingDate)
	p.TrainingURL = strings.TrimSpace(p.TrainingURL)
	p.Purpose = strings.TrimSpace(p.Purpose)
	p.IdempotencyKey = strings.TrimSpace(p.IdempotencyKey)
	p.Phone = strings.TrimSpace(p.Phone)
	p.Email = strings.TrimSpace(p.Email)
	p.Position = strings.TrimSpace(p.Position)
	p.Division = strings.TrimSpace(p.Division)
	if p.Title == "" || p.Provider == "" || p.Purpose == "" || p.TrainingDate == "" || p.Phone == "" || p.Email == "" || p.Position == "" || p.Division == "" || p.IdempotencyKey == "" || p.TrainingCost < 0 || p.TransportCost < 0 || p.AccommodationCost < 0 {
		fail(c, 400, "Data IDP dan biaya wajib valid.")
		return
	}
	if _, err := time.Parse("2006-01-02", p.TrainingDate); err != nil {
		fail(c, 400, "Tanggal training harus valid.")
		return
	}
	if p.TrainingURL != "" {
		v, e := url.ParseRequestURI(p.TrainingURL)
		if e != nil || v.Scheme == "" || v.Host == "" {
			fail(c, 400, "Link training harus berupa URL lengkap.")
			return
		}
	}
	var existing string
	if a.DB.QueryRowContext(c, `SELECT id FROM idp_requests WHERE owner_id=$1 AND idempotency_key=$2`, u.ID, p.IdempotencyKey).Scan(&existing) == nil {
		getIDP(c, a, existing)
		return
	}
	id := ksuid.New().String()
	number := "IDP-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:6])
	total := p.TrainingCost + p.TransportCost + p.AccommodationCost
	_, err := a.DB.ExecContext(c, `INSERT INTO idp_requests(id,request_number,owner_id,title,provider,training_date,training_url,purpose,training_cost,transport_cost,accommodation_cost,total_cost,status,idempotency_key,submitted_at,phone,email,position,division) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'Submitted',$13,now(),$14,$15,$16,$17)`, id, number, u.ID, p.Title, p.Provider, p.TrainingDate, p.TrainingURL, p.Purpose, p.TrainingCost, p.TransportCost, p.AccommodationCost, total, p.IdempotencyKey, p.Phone, p.Email, p.Position, p.Division)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = a.DB.ExecContext(c, `INSERT INTO idp_events(id,request_id,actor_id,action,to_status) VALUES($1,$2,$3,'submitted','Submitted')`, ksuid.New().String(), id, u.ID)
	rows, _ := a.DB.QueryContext(c, `SELECT DISTINCT u.id FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.status='Active' AND p.permission_key='idp.review'`)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var reviewer string
			if rows.Scan(&reviewer) == nil {
				_, _ = a.DB.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'idp_review','IDP baru perlu direview',$3,$4)`, ksuid.New().String(), reviewer, fmt.Sprintf("%s mengajukan %q (%s).", u.Name, p.Title, number), "/services/idp/"+id+"?view=review")
			}
		}
	}
	broadcastNotification()
	getIDP(c, a, id)
}
func getIDP(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	x, e := scanIDP(c, a, id)
	if e == sql.ErrNoRows {
		fail(c, 404, "IDP tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if !idpAllowed(a, u, x) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	rows, _ := a.DB.QueryContext(c, `SELECT e.action,COALESCE(e.from_status,''),e.to_status,e.note,e.created_at,u.name FROM idp_events e JOIN users u ON u.id=e.actor_id WHERE e.request_id=$1 ORDER BY e.created_at`, id)
	history := []gin.H{}
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var action, from, to, note, actor string
			var at time.Time
			if rows.Scan(&action, &from, &to, &note, &at, &actor) == nil {
				history = append(history, gin.H{"action": action, "from": from, "to": to, "note": note, "actor": actor, "createdAt": at})
			}
		}
	}
	ok(c, gin.H{"request": x, "history": history})
}
func idpAction(c *gin.Context, a *auth.Service, id, next string) {
	u, _ := current(c)
	if !a.Can(u, "idp.review") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Note string `json:"note"`
	}
	if c.Request.ContentLength > 0 && !bind(c, &p) {
		return
	}
	p.Note = strings.TrimSpace(p.Note)
	if (next == "Rejected" || next == "Need Revision") && p.Note == "" {
		fail(c, 400, "Catatan wajib diisi.")
		return
	}
	tx, e := a.DB.BeginTx(c, nil)
	if e != nil {
		writeError(c, e)
		return
	}
	defer tx.Rollback()
	var owner, status, title string
	var version int
	if e = tx.QueryRowContext(c, `SELECT owner_id,status,title,version FROM idp_requests WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &status, &title, &version); e == sql.ErrNoRows {
		fail(c, 404, "IDP tidak ditemukan.")
		return
	}
	if e != nil {
		writeError(c, e)
		return
	}
	if owner == u.ID {
		fail(c, 403, "Pemohon tidak dapat mereview request sendiri.")
		return
	}
	if (next == "Under Review" && status != "Submitted") || (next != "Under Review" && status != "Under Review") {
		fail(c, 409, "Aksi tidak tersedia untuk status saat ini.")
		return
	}
	if _, e = tx.ExecContext(c, `UPDATE idp_requests SET status=$2,note=$3,version=version+1,updated_at=now() WHERE id=$1 AND version=$4`, id, next, p.Note, version); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO idp_events(id,request_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, strings.ToLower(strings.ReplaceAll(next, " ", "_")), status, next, p.Note); e != nil {
		writeError(c, e)
		return
	}
	if _, e = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,$3,$4,$5,$6)`, ksuid.New().String(), owner, "idp_"+strings.ToLower(strings.ReplaceAll(next, " ", "_")), "IDP diperbarui", fmt.Sprintf("Pengajuan %q berubah menjadi %s. %s", title, next, p.Note), "/services/idp/"+id); e != nil {
		writeError(c, e)
		return
	}
	if e = tx.Commit(); e != nil {
		writeError(c, e)
		return
	}
	broadcastNotification()
	getIDP(c, a, id)
}

func resubmitIDP(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var status, owner string
	if err := a.DB.QueryRowContext(c, `SELECT status,owner_id FROM idp_requests WHERE id=$1`, id).Scan(&status, &owner); err == sql.ErrNoRows {
		fail(c, 404, "IDP tidak ditemukan.")
		return
	} else if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID || !a.Can(u, "idp.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if status != "Need Revision" {
		fail(c, 409, "Hanya IDP berstatus Need Revision yang dapat dikirim ulang.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(c, `UPDATE idp_requests SET status='Submitted',note='',version=version+1,submitted_at=now(),updated_at=now() WHERE id=$1 AND status='Need Revision'`, id); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO idp_events(id,request_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'resubmitted','Need Revision','Submitted','Pemohon mengirim ulang perbaikan IDP.')`, ksuid.New().String(), id, u.ID); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	getIDP(c, a, id)
}
func updateIDP(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p idpPayload
	if !bind(c, &p) {
		return
	}
	var owner, status string
	if err := a.DB.QueryRowContext(c, `SELECT owner_id,status FROM idp_requests WHERE id=$1`, id).Scan(&owner, &status); err == sql.ErrNoRows {
		fail(c, 404, "IDP tidak ditemukan.")
		return
	} else if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID || !a.Can(u, "idp.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if status != "Draft" && status != "Need Revision" {
		fail(c, 409, "IDP tidak dapat diedit pada status ini.")
		return
	}
	if message := validateIDP(p, status != "Draft"); message != "" {
		fail(c, 400, message)
		return
	}
	if (status != "Draft" && (strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.Phone) == "" || strings.TrimSpace(p.Email) == "" || strings.TrimSpace(p.Position) == "" || strings.TrimSpace(p.Division) == "" || strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Purpose) == "")) || p.TrainingCost < 0 || p.TransportCost < 0 || p.AccommodationCost < 0 {
		fail(c, 400, "Data IDP wajib valid.")
		return
	}
	if p.TrainingDate != "" {
		if _, err := time.Parse("2006-01-02", p.TrainingDate); err != nil {
			fail(c, 400, "Tanggal training tidak valid.")
			return
		}
	} else if status != "Draft" {
		fail(c, 400, "Tanggal training wajib diisi.")
		return
	}
	if p.TrainingURL != "" {
		v, e := url.ParseRequestURI(p.TrainingURL)
		if e != nil || (v.Scheme != "http" && v.Scheme != "https") || v.Host == "" {
			fail(c, 400, "Link training tidak valid.")
			return
		}
	}
	_, err := a.DB.ExecContext(c, `UPDATE idp_requests SET title=$2,provider=$3,training_date=NULLIF($4,'')::date,training_url=$5,purpose=$6,training_cost=$7,transport_cost=$8,accommodation_cost=$9,total_cost=$15,phone=$10,email=$11,position=$12,division=$13,version=version+1,updated_at=now() WHERE id=$1 AND owner_id=$14 AND status IN ('Draft','Need Revision')`, id, p.Title, p.Provider, p.TrainingDate, p.TrainingURL, p.Purpose, p.TrainingCost, p.TransportCost, p.AccommodationCost, p.Phone, p.Email, p.Position, p.Division, u.ID, p.TrainingCost+p.TransportCost+p.AccommodationCost)
	if err != nil {
		writeError(c, err)
		return
	}
	getIDP(c, a, id)
}
func saveIDPDraft(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "idp.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p idpPayload
	if !bind(c, &p) {
		return
	}
	if message := validateIDP(p, false); message != "" {
		fail(c, 400, message)
		return
	}
	if p.TrainingCost < 0 || p.TransportCost < 0 || p.AccommodationCost < 0 {
		fail(c, 400, "Biaya tidak boleh negatif.")
		return
	}
	if p.TrainingDate != "" {
		if _, e := time.Parse("2006-01-02", p.TrainingDate); e != nil {
			fail(c, 400, "Tanggal training tidak valid.")
			return
		}
	}
	if p.TrainingURL != "" {
		v, e := url.ParseRequestURI(p.TrainingURL)
		if e != nil || (v.Scheme != "http" && v.Scheme != "https") || v.Host == "" {
			fail(c, 400, "Link training tidak valid.")
			return
		}
	}
	id := ksuid.New().String()
	number := "IDP-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:6])
	key := ksuid.New().String()
	_, err := a.DB.ExecContext(c, `INSERT INTO idp_requests(id,request_number,owner_id,title,provider,training_date,training_url,purpose,training_cost,transport_cost,accommodation_cost,total_cost,status,idempotency_key,phone,email,position,division) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::date,$7,$8,$9,$10,$11,$17,'Draft',$12,$13,$14,$15,$16)`, id, number, u.ID, p.Title, p.Provider, p.TrainingDate, p.TrainingURL, p.Purpose, p.TrainingCost, p.TransportCost, p.AccommodationCost, key, p.Phone, p.Email, p.Position, p.Division, p.TrainingCost+p.TransportCost+p.AccommodationCost)
	if err != nil {
		writeError(c, err)
		return
	}
	getIDP(c, a, id)
}
func submitIDPDraft(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var owner, status, phone, email, position, division, title, provider, purpose, date string
	var transport, accommodation, training float64
	err = tx.QueryRowContext(c, `SELECT owner_id,status,phone,email,position,division,title,provider,purpose,COALESCE(training_date::text,''),transport_cost,accommodation_cost,training_cost FROM idp_requests WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &status, &phone, &email, &position, &division, &title, &provider, &purpose, &date, &transport, &accommodation, &training)
	if err == sql.ErrNoRows {
		fail(c, 404, "IDP tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID || !a.Can(u, "idp.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if status != "Draft" && status != "Need Revision" {
		fail(c, 409, "IDP sudah dikirim.")
		return
	}
	if phone == "" || email == "" || position == "" || division == "" || title == "" || provider == "" || purpose == "" || date == "" || transport < 0 || accommodation < 0 || training < 0 {
		fail(c, 400, "Lengkapi semua field wajib sebelum submit.")
		return
	}
	if message := validateIDP(idpPayload{Phone: phone, Email: email, Position: position, Division: division, Title: title, Provider: provider, Purpose: purpose, TrainingDate: date, TransportCost: transport, AccommodationCost: accommodation, TrainingCost: training}, true); message != "" {
		fail(c, 400, message)
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE idp_requests SET status='Submitted',submitted_at=now(),note='',version=version+1,updated_at=now() WHERE id=$1`, id); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO idp_events(id,request_id,actor_id,action,from_status,to_status) VALUES($1,$2,$3,'submitted',$4,'Submitted')`, ksuid.New().String(), id, u.ID, status); err != nil {
		writeError(c, err)
		return
	}
	var number string
	if err = tx.QueryRowContext(c, `SELECT request_number FROM idp_requests WHERE id=$1`, id).Scan(&number); err != nil {
		writeError(c, err)
		return
	}
	rows, err := tx.QueryContext(c, `SELECT DISTINCT u.id FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.status='Active' AND p.permission_key='idp.review'`)
	if err != nil {
		writeError(c, err)
		return
	}
	reviewers := []string{}
	for rows.Next() {
		var reviewer string
		if err = rows.Scan(&reviewer); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		reviewers = append(reviewers, reviewer)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		writeError(c, err)
		return
	}
	rows.Close()
	for _, reviewer := range reviewers {
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'idp_review','IDP baru perlu direview',$3,$4)`, ksuid.New().String(), reviewer, fmt.Sprintf("%s mengajukan %q (%s).", u.Name, title, number), "/services/idp/"+id+"?view=review"); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	getIDP(c, a, id)
}
func registerIDPRoutes(r *gin.RouterGroup, a *auth.Service) {
	r.GET("/idp/drafts", func(c *gin.Context) {
		u, _ := current(c)
		rows, err := a.DB.QueryContext(c, `SELECT id FROM idp_requests WHERE owner_id=$1 AND status='Draft' ORDER BY updated_at DESC`, u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		defer rows.Close()
		items := []idpRequest{}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				if x, e := scanIDP(c, a, id); e == nil {
					items = append(items, x)
				}
			}
		}
		ok(c, gin.H{"items": items})
	})
	r.POST("/idp/drafts", func(c *gin.Context) { saveIDPDraft(c, a) })
	r.POST("/idp/requests/:id/submit", func(c *gin.Context) { submitIDPDraft(c, a, c.Param("id")) })
	r.GET("/idp/requests", func(c *gin.Context) { listIDP(c, a) })
	r.POST("/idp/requests", func(c *gin.Context) { createIDP(c, a) })
	r.GET("/idp/requests/:id", func(c *gin.Context) { getIDP(c, a, c.Param("id")) })
	r.PATCH("/idp/requests/:id", func(c *gin.Context) { updateIDP(c, a, c.Param("id")) })
	r.POST("/idp/requests/:id/start-review", func(c *gin.Context) { idpAction(c, a, c.Param("id"), "Under Review") })
	r.POST("/idp/requests/:id/approve", func(c *gin.Context) { idpAction(c, a, c.Param("id"), "Approved") })
	r.POST("/idp/requests/:id/reject", func(c *gin.Context) { idpAction(c, a, c.Param("id"), "Rejected") })
	r.POST("/idp/requests/:id/request-revision", func(c *gin.Context) { idpAction(c, a, c.Param("id"), "Need Revision") })
	r.POST("/idp/requests/:id/resubmit", func(c *gin.Context) { resubmitIDP(c, a, c.Param("id")) })
}
