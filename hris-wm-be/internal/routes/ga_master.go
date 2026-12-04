package routes

import (
	"database/sql"
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

func listGADamageTypes(c *gin.Context, a *auth.Service, includeInactive bool) {
	query := `SELECT id,code,name,status FROM ga_damage_types WHERE status='Active' ORDER BY name`
	if includeInactive {
		query = `SELECT id,code,name,status FROM ga_damage_types ORDER BY name`
	}
	rows, err := a.DB.QueryContext(c, query)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, status string
		if rows.Scan(&id, &code, &name, &status) == nil {
			items = append(items, gin.H{"id": id, "code": code, "name": name, "status": status})
		}
	}
	ok(c, items)
}

func createGADamageType(c *gin.Context, a *auth.Service) {
	var p struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	p.Status = strings.TrimSpace(p.Status)
	if p.Code == "" || p.Name == "" {
		fail(c, 400, "Kode dan nama jenis kerusakan wajib diisi.")
		return
	}
	if p.Status == "" {
		p.Status = "Active"
	}
	if p.Status != "Active" && p.Status != "Inactive" {
		fail(c, 400, "Status harus Active atau Inactive.")
		return
	}
	if _, err := a.DB.ExecContext(c, `INSERT INTO ga_damage_types(id,code,name,status) VALUES($1,$2,$3,$4)`, ksuid.New().String(), p.Code, p.Name, p.Status); err != nil {
		fail(c, 409, "Kode atau nama jenis kerusakan sudah digunakan.")
		return
	}
	listGADamageTypes(c, a, true)
}

func updateGADamageType(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Name != nil {
		v := strings.TrimSpace(*p.Name)
		if v == "" {
			fail(c, 400, "Nama jenis kerusakan wajib diisi.")
			return
		}
		p.Name = &v
	}
	if p.Status != nil && *p.Status != "Active" && *p.Status != "Inactive" {
		fail(c, 400, "Status harus Active atau Inactive.")
		return
	}
	res, err := a.DB.ExecContext(c, `UPDATE ga_damage_types SET name=COALESCE($2,name),status=COALESCE($3,status),updated_at=now() WHERE id=$1`, id, p.Name, p.Status)
	if err != nil {
		fail(c, 409, "Nama jenis kerusakan sudah digunakan.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(c, 404, "Jenis kerusakan tidak ditemukan.")
		return
	}
	listGADamageTypes(c, a, true)
}

func getGAAttachment(c *gin.Context, a *auth.Service, requestID, attachmentID string) {
	u, _ := current(c)
	var owner, key, name, contentType string
	err := a.DB.QueryRowContext(c, `SELECT r.owner_id,x.object_key,x.original_name,x.content_type FROM ga_attachments x JOIN ga_requests r ON r.id=x.request_id WHERE r.id=$1 AND x.id=$2`, requestID, attachmentID).Scan(&owner, &key, &name, &contentType)
	if err == sql.ErrNoRows {
		fail(c, 404, "Foto tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if (owner == u.ID && !a.Can(u, "ga.read_own")) || (owner != u.ID && !a.Can(u, "ga.read_queue")) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if a.Storage == nil {
		fail(c, 503, "Penyimpanan foto belum tersedia.")
		return
	}
	object, err := a.Storage.Open(c, key)
	if err != nil {
		fail(c, 404, "Foto tidak tersedia di penyimpanan.")
		return
	}
	defer object.Close()
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", "inline; filename=\""+strings.ReplaceAll(name, "\"", "")+"\"")
	c.Header("Cache-Control", "private, no-store")
	if _, err = io.Copy(c.Writer, object); err != nil {
		return
	}
}
