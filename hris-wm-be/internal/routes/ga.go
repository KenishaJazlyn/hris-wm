package routes

import (
	"bytes"
	"database/sql"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type gaRequest struct {
	ID                string     `json:"id"`
	RequestNumber     string     `json:"requestNumber"`
	RequesterName     string     `json:"requesterName"`
	OwnerID           string     `json:"ownerId"`
	BranchID          string     `json:"branchId"`
	RequestType       string     `json:"requestType"`
	Urgency           string     `json:"urgency"`
	ItemName          string     `json:"itemName"`
	Quantity          int        `json:"quantity"`
	Description       string     `json:"description"`
	RequesterPosition string     `json:"requesterPosition"`
	BranchName        string     `json:"branchName"`
	BrandPreference   string     `json:"brandPreference"`
	RequestReason     string     `json:"requestReason"`
	ReferenceURL      string     `json:"referenceUrl"`
	DamageType        string     `json:"damageType"`
	DamageTypeID      string     `json:"damageTypeId"`
	Attachments       []gin.H    `json:"attachments"`
	OperationalStatus string     `json:"operationalStatus"`
	Status            string     `json:"status"`
	Version           int        `json:"version"`
	SubmittedAt       *time.Time `json:"submittedAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

func scanGA(c *gin.Context, a *auth.Service, id string) (gaRequest, error) {
	var x gaRequest
	err := a.DB.QueryRowContext(c, `SELECT r.id,r.request_number,r.owner_id,r.branch_id,r.request_type,r.urgency,r.item_name,r.quantity,r.description,u.name,r.requester_position,b.name,r.brand_preference,r.request_reason,r.reference_url,COALESCE(dt.name,r.damage_type),r.damage_type,r.operational_status,r.status,r.version,r.submitted_at,r.updated_at FROM ga_requests r JOIN users u ON u.id=r.owner_id JOIN branches b ON b.id=r.branch_id LEFT JOIN ga_damage_types dt ON dt.id=r.damage_type WHERE r.id=$1`, id).Scan(&x.ID, &x.RequestNumber, &x.OwnerID, &x.BranchID, &x.RequestType, &x.Urgency, &x.ItemName, &x.Quantity, &x.Description, &x.RequesterName, &x.RequesterPosition, &x.BranchName, &x.BrandPreference, &x.RequestReason, &x.ReferenceURL, &x.DamageType, &x.DamageTypeID, &x.OperationalStatus, &x.Status, &x.Version, &x.SubmittedAt, &x.UpdatedAt)
	return x, err
}
func gaAllowed(a *auth.Service, u auth.User, x gaRequest) bool {
	return x.OwnerID == u.ID && a.Can(u, "ga.read_own") || a.Can(u, "ga.read_queue")
}
func listGA(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	review := c.Query("view") == "review" || c.Query("view") == "" && a.Can(u, "ga.read_queue")
	if review && !a.Can(u, "ga.read_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if !review && !a.Can(u, "ga.read_own") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	args := []any{}
	where := "WHERE status <> 'Draft'"
	if !review {
		args = append(args, u.ID)
		where += " AND owner_id=$1"
	} else {
		args = append(args, u.ID)
		where += " AND owner_id<>$1"
	}
	rows, err := a.DB.QueryContext(c, `SELECT id FROM ga_requests `+where+` ORDER BY CASE urgency WHEN 'P0' THEN 1 WHEN 'P1' THEN 2 ELSE 3 END,submitted_at ASC`, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gaRequest{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			x, e := scanGA(c, a, id)
			if e == nil {
				items = append(items, x)
			}
		}
	}
	ok(c, gin.H{"items": items, "reviewer": review})
}
func createGA(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "ga.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		BranchID, RequestType, Urgency, ItemName, Description, RequesterPosition, BrandPreference, RequestReason, ReferenceURL, DamageType, IdempotencyKey string
		Quantity                                                                                                                                           int `json:"quantity"`
	}
	var photoHeaders []*multipart.FileHeader
	if isMultipartRequest(c) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<20)
		if c.Request.ContentLength > 16<<20 {
			fail(c, 413, "Total upload foto maksimal 15 MB.")
			return
		}
		if err := c.Request.ParseMultipartForm(16 << 20); err != nil {
			fail(c, 400, "Form request atau foto tidak dapat dibaca.")
			return
		}
		p.BranchID, p.RequestType, p.Urgency = c.PostForm("branchId"), c.PostForm("requestType"), c.PostForm("urgency")
		p.ItemName, p.Description = c.PostForm("itemName"), c.PostForm("description")
		p.RequesterPosition, p.BrandPreference, p.RequestReason = c.PostForm("requesterPosition"), c.PostForm("brandPreference"), c.PostForm("requestReason")
		p.ReferenceURL, p.DamageType, p.IdempotencyKey = c.PostForm("referenceUrl"), c.PostForm("damageType"), c.PostForm("idempotencyKey")
		p.Quantity, _ = strconv.Atoi(c.PostForm("quantity"))
		photoHeaders = c.Request.MultipartForm.File["photos"]
	} else if !bind(c, &p) {
		return
	}
	p.BranchID = strings.TrimSpace(p.BranchID)
	p.RequestType = strings.TrimSpace(p.RequestType)
	p.Urgency = strings.TrimSpace(p.Urgency)
	p.ItemName = strings.TrimSpace(p.ItemName)
	p.Description = strings.TrimSpace(p.Description)
	p.RequesterPosition = strings.TrimSpace(p.RequesterPosition)
	p.BrandPreference = strings.TrimSpace(p.BrandPreference)
	p.RequestReason = strings.TrimSpace(p.RequestReason)
	p.ReferenceURL = strings.TrimSpace(p.ReferenceURL)
	p.DamageType = strings.TrimSpace(p.DamageType)
	p.IdempotencyKey = strings.TrimSpace(p.IdempotencyKey)
	itemRequired := p.RequestType == "Goods" && p.ItemName == ""
	quantityInvalid := p.RequestType == "Goods" && p.Quantity < 1
	var validationErrors []string
	if p.BranchID == "" {
		validationErrors = append(validationErrors, "Cabang wajib dipilih.")
	}
	if p.RequesterPosition == "" {
		validationErrors = append(validationErrors, "Posisi wajib diisi.")
	}
	if p.RequestType != "Goods" && p.RequestType != "Damage" {
		validationErrors = append(validationErrors, "Jenis request tidak valid.")
	}
	if p.Urgency != "P0" && p.Urgency != "P1" && p.Urgency != "P2" {
		validationErrors = append(validationErrors, "Urgensi harus P0, P1, atau P2.")
	}
	if itemRequired {
		validationErrors = append(validationErrors, "Nama barang wajib diisi.")
	}
	if quantityInvalid {
		validationErrors = append(validationErrors, "Kuantitas harus berupa bilangan bulat minimal 1.")
	}
	if p.RequestType == "Goods" && len(p.RequestReason) < 10 {
		validationErrors = append(validationErrors, "Alasan permintaan wajib diisi minimal 10 karakter.")
	}
	if p.RequestType == "Goods" && len(p.RequestReason) > 1000 {
		validationErrors = append(validationErrors, "Alasan permintaan maksimal 1000 karakter.")
	}
	if p.ReferenceURL != "" {
		parsed, err := url.ParseRequestURI(p.ReferenceURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			validationErrors = append(validationErrors, "Link referensi harus berupa URL lengkap yang diawali http:// atau https://.")
		}
	}
	if p.RequestType == "Damage" && p.DamageType == "" {
		validationErrors = append(validationErrors, "Jenis kerusakan wajib dipilih dari daftar.")
	}
	if p.RequestType == "Damage" && len(p.Description) < 10 {
		validationErrors = append(validationErrors, "Detail kerusakan wajib diisi minimal 10 karakter.")
	}
	if p.RequestType == "Damage" && len(p.Description) > 2000 {
		validationErrors = append(validationErrors, "Detail kerusakan maksimal 2000 karakter.")
	}
	if p.IdempotencyKey == "" {
		validationErrors = append(validationErrors, "Kunci pengiriman tidak tersedia. Tutup form dan coba lagi.")
	}
	if len(validationErrors) > 0 {
		fail(c, 400, strings.Join(validationErrors, " "))
		return
	}
	if p.RequestType == "Damage" && len(photoHeaders) > 3 {
		fail(c, 400, "Maksimal 3 foto kerusakan.")
		return
	}
	if p.RequestType == "Goods" && len(photoHeaders) > 0 {
		fail(c, 400, "Lampiran foto hanya tersedia untuk request Perbaikan / Kerusakan.")
		return
	}
	if p.RequestType == "Damage" {
		var activeType bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM ga_damage_types WHERE id=$1 AND status='Active')`, p.DamageType).Scan(&activeType); err != nil || !activeType {
			fail(c, 400, "Jenis kerusakan sudah tidak aktif atau tidak valid. Pilih kembali dari master data.")
			return
		}
	}
	var active bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1 AND status='Active')`, p.BranchID).Scan(&active); err != nil || !active {
		fail(c, 400, "Branch harus aktif.")
		return
	}
	id := ksuid.New().String()
	number := "GA-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:6])
	var existing string
	if err := a.DB.QueryRowContext(c, `SELECT id FROM ga_requests WHERE owner_id=$1 AND idempotency_key=$2`, u.ID, p.IdempotencyKey).Scan(&existing); err == nil {
		getGA(c, a, existing)
		return
	}
	type savedPhoto struct {
		id, key, name, contentType string
		size                       int64
	}
	photos := []savedPhoto{}
	cleanupPhotos := func() {
		for _, photo := range photos {
			_ = a.Storage.Remove(c, photo.key)
		}
	}
	for _, header := range photoHeaders {
		if header.Size <= 0 || header.Size > 5<<20 {
			cleanupPhotos()
			fail(c, 413, fmt.Sprintf("Foto %q melebihi ukuran maksimal 5 MB.", filepath.Base(header.Filename)))
			return
		}
		ext := strings.ToLower(filepath.Ext(header.Filename))
		allowedTypes := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
		contentType, allowed := allowedTypes[ext]
		if !allowed {
			cleanupPhotos()
			fail(c, 400, fmt.Sprintf("Foto %q harus berformat JPG, PNG, atau WEBP.", filepath.Base(header.Filename)))
			return
		}
		file, err := header.Open()
		if err != nil {
			cleanupPhotos()
			fail(c, 400, "Foto gagal dibaca.")
			return
		}
		buffer := make([]byte, 512)
		n, readErr := file.Read(buffer)
		_, _ = file.Seek(0, io.SeekStart)
		validImage := false
		switch contentType {
		case "image/jpeg":
			validImage = n >= 3 && bytes.Equal(buffer[:3], []byte{0xff, 0xd8, 0xff})
		case "image/png":
			validImage = n >= 8 && bytes.Equal(buffer[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
		case "image/webp":
			validImage = n >= 12 && string(buffer[:4]) == "RIFF" && string(buffer[8:12]) == "WEBP"
		}
		if readErr != nil && readErr != io.EOF || !validImage {
			file.Close()
			cleanupPhotos()
			fail(c, 400, fmt.Sprintf("Isi file %q tidak sesuai dengan format %s.", filepath.Base(header.Filename), strings.TrimPrefix(ext, ".")))
			return
		}
		if a.Storage == nil {
			file.Close()
			cleanupPhotos()
			fail(c, 503, "Penyimpanan foto MinIO belum dikonfigurasi.")
			return
		}
		key, err := a.Storage.Put(c, "ga/"+ksuid.New().String()+ext, contentType, header.Size, file)
		file.Close()
		if err != nil {
			cleanupPhotos()
			fail(c, 502, fmt.Sprintf("Foto %q gagal disimpan ke MinIO. Request belum dibuat.", filepath.Base(header.Filename)))
			return
		}
		photos = append(photos, savedPhoto{id: ksuid.New().String(), key: key, name: filepath.Base(header.Filename), contentType: contentType, size: header.Size})
	}
	if p.RequestType == "Damage" {
		if err := a.DB.QueryRowContext(c, `SELECT name FROM ga_damage_types WHERE id=$1 AND status='Active'`, p.DamageType).Scan(&p.ItemName); err != nil {
			cleanupPhotos()
			fail(c, 400, "Jenis kerusakan tidak aktif lagi. Pilih kembali dari daftar.")
			return
		}
		if p.Quantity < 1 {
			p.Quantity = 1
		}
	} else {
		p.Description = ""
	}
	_, err := a.DB.ExecContext(c, `INSERT INTO ga_requests(id,request_number,owner_id,branch_id,request_type,urgency,item_name,quantity,description,requester_position,brand_preference,request_reason,reference_url,damage_type,idempotency_key,status) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'Submitted') ON CONFLICT (owner_id,idempotency_key) WHERE idempotency_key <> '' DO NOTHING`, id, number, u.ID, p.BranchID, p.RequestType, p.Urgency, p.ItemName, p.Quantity, p.Description, p.RequesterPosition, p.BrandPreference, p.RequestReason, p.ReferenceURL, p.DamageType, p.IdempotencyKey)
	if err != nil {
		cleanupPhotos()
		writeError(c, err)
		return
	}
	var inserted string
	if err = a.DB.QueryRowContext(c, `SELECT id FROM ga_requests WHERE owner_id=$1 AND idempotency_key=$2`, u.ID, p.IdempotencyKey).Scan(&inserted); err != nil {
		cleanupPhotos()
		writeError(c, err)
		return
	}
	if inserted != id {
		cleanupPhotos()
		getGA(c, a, inserted)
		return
	}
	for _, photo := range photos {
		if _, err = a.DB.ExecContext(c, `INSERT INTO ga_attachments(id,request_id,object_key,original_name,content_type,size_bytes,uploaded_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, photo.id, id, photo.key, photo.name, photo.contentType, photo.size, u.ID); err != nil {
			_, _ = a.DB.ExecContext(c, `DELETE FROM ga_attachments WHERE request_id=$1`, id)
			_, _ = a.DB.ExecContext(c, `DELETE FROM ga_requests WHERE id=$1`, id)
			cleanupPhotos()
			writeError(c, err)
			return
		}
	}
	if _, err = a.DB.ExecContext(c, `INSERT INTO ga_events(id,request_id,actor_id,action,to_status) VALUES($1,$2,$3,'submitted','Submitted')`, ksuid.New().String(), id, u.ID); err != nil {
		_, _ = a.DB.ExecContext(c, `DELETE FROM ga_attachments WHERE request_id=$1`, id)
		_, _ = a.DB.ExecContext(c, `DELETE FROM ga_requests WHERE id=$1`, id)
		cleanupPhotos()
		writeError(c, err)
		return
	}
	rows, _ := a.DB.QueryContext(c, `SELECT DISTINCT u.id FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.status='Active' AND p.permission_key='ga.review'`)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var reviewer string
			if rows.Scan(&reviewer) == nil {
				requestLabel := p.ItemName
				if p.RequestType == "Damage" {
					requestLabel = "laporan kerusakan: " + p.ItemName
				}
				body := fmt.Sprintf("%s mengajukan request %q (No. %s). Mohon ditinjau.", u.Name, requestLabel, number)
				_, _ = a.DB.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'ga_review','Pengajuan General Affairs baru',$3,$4)`, ksuid.New().String(), reviewer, body, "/ga/"+id+"?view=review")
			}
		}
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "requestNumber": number, "status": "Submitted"})
}
func getGA(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	x, err := scanGA(c, a, id)
	if err == sql.ErrNoRows {
		fail(c, 404, "GA request tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if !gaAllowed(a, u, x) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	attachmentRows, attachmentErr := a.DB.QueryContext(c, `SELECT id,original_name,content_type,size_bytes,created_at FROM ga_attachments WHERE request_id=$1 ORDER BY created_at`, id)
	if attachmentErr != nil {
		writeError(c, attachmentErr)
		return
	}
	attachments := []gin.H{}
	for attachmentRows.Next() {
		var attachmentID, name, contentType string
		var size int64
		var createdAt time.Time
		if attachmentRows.Scan(&attachmentID, &name, &contentType, &size, &createdAt) == nil {
			attachments = append(attachments, gin.H{"id": attachmentID, "name": name, "type": contentType, "size": size, "createdAt": createdAt, "url": "/api/hris/ga/requests/" + id + "/attachments/" + attachmentID})
		}
	}
	attachmentRows.Close()
	x.Attachments = attachments
	rows, _ := a.DB.QueryContext(c, `SELECT e.action,COALESCE(e.from_status,''),e.to_status,e.note,e.created_at,u.name FROM ga_events e JOIN users u ON u.id=e.actor_id WHERE e.request_id=$1 ORDER BY e.created_at ASC`, id)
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
func gaAction(c *gin.Context, a *auth.Service, id, next string) {
	u, _ := current(c)
	if !a.Can(u, "ga.review") {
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
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var owner, status, itemName string
	var version int
	if err = tx.QueryRowContext(c, `SELECT owner_id,status,version,item_name FROM ga_requests WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &status, &version, &itemName); err == sql.ErrNoRows {
		fail(c, 404, "GA request tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if owner == u.ID {
		fail(c, 403, "Pemohon tidak dapat memverifikasi pengajuan sendiri.")
		return
	}
	if (next == "Under Review" && status != "Submitted") || (next != "Under Review" && status != "Under Review") {
		fail(c, 409, "Aksi ini tidak tersedia untuk status request saat ini.")
		return
	}
	if next == "Under Review" || next == "Approved" || next == "Rejected" || next == "Need Revision" {
		_, err = tx.ExecContext(c, `UPDATE ga_requests SET status=$2,version=version+1,updated_at=now() WHERE id=$1 AND version=$3`, id, next, version)
		if err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO ga_events(id,request_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, strings.ToLower(strings.ReplaceAll(next, " ", "_")), status, next, p.Note); err != nil {
			writeError(c, err)
			return
		}
		title := "Request General Affairs diperbarui"
		body := fmt.Sprintf("Request General Affairs %q Anda sedang direview oleh %s.", itemName, u.Name)
		if next == "Approved" {
			title = "Request General Affairs disetujui"
			body = fmt.Sprintf("Request General Affairs %q Anda telah disetujui.", itemName)
		} else if next == "Rejected" {
			title = "Request General Affairs ditolak"
			body = fmt.Sprintf("Request General Affairs %q Anda ditolak. Alasan: %s", itemName, p.Note)
		} else if next == "Need Revision" {
			title = "Request General Affairs perlu direvisi"
			body = fmt.Sprintf("Request General Affairs %q Anda perlu direvisi. Catatan reviewer: %s", itemName, p.Note)
		}
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,$3,$4,$5,$6)`, ksuid.New().String(), owner, "ga_"+strings.ToLower(strings.ReplaceAll(next, " ", "_")), title, body, "/ga/"+id); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	getGA(c, a, id)
}
func registerGARoutes(secured *gin.RouterGroup, a *auth.Service) {
	secured.GET("/ga/requests", func(c *gin.Context) { listGA(c, a) })
	secured.POST("/ga/requests", func(c *gin.Context) { createGA(c, a) })
	secured.GET("/ga/requests/:id", func(c *gin.Context) { getGA(c, a, c.Param("id")) })
	secured.POST("/ga/requests/:id/resubmit", func(c *gin.Context) { resubmitGA(c, a, c.Param("id")) })
	secured.POST("/ga/requests/:id/start-review", func(c *gin.Context) { gaAction(c, a, c.Param("id"), "Under Review") })
	secured.POST("/ga/requests/:id/approve", func(c *gin.Context) { gaAction(c, a, c.Param("id"), "Approved") })
	secured.POST("/ga/requests/:id/reject", func(c *gin.Context) { gaAction(c, a, c.Param("id"), "Rejected") })
	secured.POST("/ga/requests/:id/request-revision", func(c *gin.Context) { gaAction(c, a, c.Param("id"), "Need Revision") })
}
