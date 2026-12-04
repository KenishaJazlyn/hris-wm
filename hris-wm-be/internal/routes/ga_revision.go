package routes

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

func isMultipartRequest(c *gin.Context) bool {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	return err == nil && strings.EqualFold(mediaType, "multipart/form-data")
}

func resubmitGA(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Urgency         string `json:"urgency"`
		ItemName        string `json:"itemName"`
		Quantity        int    `json:"quantity"`
		BrandPreference string `json:"brandPreference"`
		RequestReason   string `json:"requestReason"`
		ReferenceURL    string `json:"referenceUrl"`
		DamageType      string `json:"damageType"`
		Description     string `json:"description"`
	}
	var photoHeaders []*multipart.FileHeader
	keepIDs := []string{}
	if isMultipartRequest(c) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<20)
		if err := c.Request.ParseMultipartForm(16 << 20); err != nil {
			fail(c, 400, "Data revisi atau foto tidak dapat dibaca.")
			return
		}
		p.Urgency = c.PostForm("urgency")
		p.ItemName = c.PostForm("itemName")
		p.Quantity, _ = strconv.Atoi(c.PostForm("quantity"))
		p.BrandPreference = c.PostForm("brandPreference")
		p.RequestReason = c.PostForm("requestReason")
		p.ReferenceURL = c.PostForm("referenceUrl")
		p.DamageType = c.PostForm("damageType")
		p.Description = c.PostForm("description")
		photoHeaders = c.Request.MultipartForm.File["photos"]
		keepIDs = c.Request.PostForm["keepAttachmentIds"]
	} else if !bind(c, &p) {
		return
	}
	p.Urgency = strings.TrimSpace(p.Urgency)
	p.ItemName = strings.TrimSpace(p.ItemName)
	p.BrandPreference = strings.TrimSpace(p.BrandPreference)
	p.RequestReason = strings.TrimSpace(p.RequestReason)
	p.ReferenceURL = strings.TrimSpace(p.ReferenceURL)
	p.DamageType = strings.TrimSpace(p.DamageType)
	p.Description = strings.TrimSpace(p.Description)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var owner, requestType, status, itemName, requestNumber string
	var version int
	err = tx.QueryRowContext(c, `SELECT owner_id,request_type,status,version,item_name,request_number FROM ga_requests WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &requestType, &status, &version, &itemName, &requestNumber)
	if err == sql.ErrNoRows {
		fail(c, 404, "GA request tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID {
		fail(c, 403, "Anda hanya dapat mengirim ulang request milik sendiri.")
		return
	}
	if status != "Need Revision" {
		fail(c, 409, "Hanya request berstatus Need Revision yang dapat dikirim ulang.")
		return
	}
	type oldAttachment struct{ id, key string }
	oldAttachments := []oldAttachment{}
	attachmentRows, err := tx.QueryContext(c, `SELECT id,object_key FROM ga_attachments WHERE request_id=$1 ORDER BY created_at`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	for attachmentRows.Next() {
		var item oldAttachment
		if err = attachmentRows.Scan(&item.id, &item.key); err != nil {
			attachmentRows.Close()
			writeError(c, err)
			return
		}
		oldAttachments = append(oldAttachments, item)
	}
	attachmentRows.Close()
	if !isMultipartRequest(c) {
		for _, item := range oldAttachments {
			keepIDs = append(keepIDs, item.id)
		}
	}
	known := map[string]oldAttachment{}
	for _, item := range oldAttachments {
		known[item.id] = item
	}
	keep := map[string]bool{}
	for _, attachmentID := range keepIDs {
		if _, ok := known[attachmentID]; !ok {
			fail(c, 400, "Foto yang dipertahankan tidak termasuk dalam request ini.")
			return
		}
		keep[attachmentID] = true
	}
	if len(keep)+len(photoHeaders) > 3 {
		fail(c, 400, "Total foto kerusakan setelah revisi maksimal 3 file.")
		return
	}
	if p.Urgency != "P0" && p.Urgency != "P1" && p.Urgency != "P2" {
		fail(c, 400, "Urgensi harus P0, P1, atau P2.")
		return
	}
	if requestType == "Goods" {
		if p.ItemName == "" {
			fail(c, 400, "Nama barang wajib diisi.")
			return
		}
		itemName = p.ItemName
		if p.Quantity < 1 {
			fail(c, 400, "Kuantitas harus bilangan bulat positif minimal 1.")
			return
		}
		if len(p.RequestReason) < 10 || len(p.RequestReason) > 1000 {
			fail(c, 400, "Alasan permintaan harus 10 sampai 1000 karakter.")
			return
		}
		if p.ReferenceURL != "" {
			parsed, e := url.ParseRequestURI(p.ReferenceURL)
			if e != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				fail(c, 400, "Link referensi harus URL lengkap http atau https.")
				return
			}
		}
	} else {
		if p.DamageType == "" {
			fail(c, 400, "Jenis kerusakan wajib dipilih.")
			return
		}
		if len(p.Description) < 10 || len(p.Description) > 2000 {
			fail(c, 400, "Detail kerusakan harus 10 sampai 2000 karakter.")
			return
		}
		if err = tx.QueryRowContext(c, `SELECT name FROM ga_damage_types WHERE id=$1 AND status='Active'`, p.DamageType).Scan(&p.ItemName); err != nil {
			fail(c, 400, "Jenis kerusakan tidak aktif atau tidak valid.")
			return
		}
		itemName = p.ItemName
		p.Quantity = 1
	}
	type uploadedPhoto struct {
		id, key, name, contentType string
		size                       int64
	}
	uploaded := []uploadedPhoto{}
	committed := false
	defer func() {
		if !committed && a.Storage != nil {
			for _, photo := range uploaded {
				_ = a.Storage.Remove(c, photo.key)
			}
		}
	}()
	for _, header := range photoHeaders {
		name := filepath.Base(header.Filename)
		ext := strings.ToLower(filepath.Ext(name))
		if header.Size <= 0 || header.Size > 5<<20 {
			fail(c, 413, fmt.Sprintf("Foto %q melebihi ukuran maksimal 5 MB.", name))
			return
		}
		contentType, ok := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[ext]
		if !ok {
			fail(c, 400, fmt.Sprintf("Foto %q harus berformat JPG, PNG, atau WEBP.", name))
			return
		}
		file, e := header.Open()
		if e != nil {
			fail(c, 400, "Foto revisi gagal dibaca.")
			return
		}
		buffer := make([]byte, 512)
		n, readErr := file.Read(buffer)
		_, _ = file.Seek(0, io.SeekStart)
		valid := false
		switch contentType {
		case "image/jpeg":
			valid = n >= 3 && bytes.Equal(buffer[:3], []byte{0xff, 0xd8, 0xff})
		case "image/png":
			valid = n >= 8 && bytes.Equal(buffer[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
		case "image/webp":
			valid = n >= 12 && string(buffer[:4]) == "RIFF" && string(buffer[8:12]) == "WEBP"
		}
		if (readErr != nil && readErr != io.EOF) || !valid {
			file.Close()
			fail(c, 400, fmt.Sprintf("Isi file %q tidak sesuai dengan format %s.", name, strings.TrimPrefix(ext, ".")))
			return
		}
		if a.Storage == nil {
			file.Close()
			fail(c, 503, "Penyimpanan foto MinIO belum dikonfigurasi.")
			return
		}
		key, e := a.Storage.Put(c, "ga/"+ksuid.New().String()+ext, contentType, header.Size, file)
		file.Close()
		if e != nil {
			fail(c, 502, fmt.Sprintf("Foto %q gagal disimpan ke MinIO. Revisi belum dikirim.", name))
			return
		}
		uploaded = append(uploaded, uploadedPhoto{id: ksuid.New().String(), key: key, name: name, contentType: contentType, size: header.Size})
	}
	_, err = tx.ExecContext(c, `UPDATE ga_requests SET urgency=$2,item_name=$3,quantity=$4,brand_preference=$5,request_reason=$6,reference_url=$7,damage_type=$8,description=$9,status='Submitted',version=version+1,updated_at=now() WHERE id=$1 AND version=$10`, id, p.Urgency, p.ItemName, p.Quantity, p.BrandPreference, p.RequestReason, p.ReferenceURL, p.DamageType, p.Description, version)
	if err != nil {
		writeError(c, err)
		return
	}
	for _, photo := range uploaded {
		if _, err = tx.ExecContext(c, `INSERT INTO ga_attachments(id,request_id,object_key,original_name,content_type,size_bytes,uploaded_by) VALUES($1,$2,$3,$4,$5,$6,$7)`, photo.id, id, photo.key, photo.name, photo.contentType, photo.size, u.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	for _, item := range oldAttachments {
		if !keep[item.id] {
			if _, err = tx.ExecContext(c, `DELETE FROM ga_attachments WHERE id=$1 AND request_id=$2`, item.id, id); err != nil {
				writeError(c, err)
				return
			}
		}
	}
	if _, err = tx.ExecContext(c, `INSERT INTO ga_events(id,request_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'resubmitted','Need Revision','Submitted','Pemohon mengirim ulang perbaikan request.')`, ksuid.New().String(), id, u.ID); err != nil {
		writeError(c, err)
		return
	}
	rows, err := tx.QueryContext(c, `SELECT DISTINCT u.id FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.status='Active' AND p.permission_key='ga.review'`)
	if err != nil {
		writeError(c, err)
		return
	}
	for rows.Next() {
		var reviewer string
		if err = rows.Scan(&reviewer); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		requestLabel := itemName
		if requestType == "Damage" {
			requestLabel = "laporan kerusakan: " + itemName
		}
		body := u.Name + " mengirim ulang request " + requestLabel + " (No. " + requestNumber + "). Mohon ditinjau ulang."
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'ga_review','Pengajuan General Affairs diperbarui',$3,$4)`, ksuid.New().String(), reviewer, body, "/ga/"+id); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
	}
	rows.Close()
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	committed = true
	if a.Storage != nil {
		for _, item := range oldAttachments {
			if !keep[item.id] {
				_ = a.Storage.Remove(c, item.key)
			}
		}
	}
	broadcastNotification()
	getGA(c, a, id)
}
