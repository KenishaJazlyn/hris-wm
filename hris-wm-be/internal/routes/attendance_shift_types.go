package routes

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

type shiftTypeInput struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Start string `json:"start"`
	End   string `json:"end"`
	Off   bool   `json:"off"`
}

func validShiftType(p *shiftTypeInput) bool {
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	if !regexp.MustCompile(`^[A-Z]$`).MatchString(p.Code) || len(p.Name) == 0 || len(p.Name) > 45 {
		return false
	}
	if p.Off {
		return p.Start == "" && p.End == ""
	}
	start, e1 := time.Parse("15:04", p.Start)
	end, e2 := time.Parse("15:04", p.End)
	return e1 == nil && e2 == nil && !end.Equal(start)
}

func attendanceShiftTypes(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT t.id,t.code,t.name,COALESCE(to_char(t.start_time,'HH24:MI'),''),COALESCE(to_char(t.end_time,'HH24:MI'),''),t.is_off,t.version,EXISTS(SELECT 1 FROM attendance_shifts s WHERE (t.is_off AND s.is_off) OR (NOT t.is_off AND s.start_time=t.start_time AND s.end_time=t.end_time)) FROM attendance_shift_types t ORDER BY t.code`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, start, end string
		var locked, off bool
		var version int
		if rows.Scan(&id, &code, &name, &start, &end, &off, &version, &locked) != nil {
			fail(c, 500, "Gagal membaca katalog shift.")
			return
		}
		items = append(items, gin.H{"id": id, "code": code, "name": name, "start": start, "end": end, "off": off, "version": version, "locked": locked})
	}
	if rows.Err() != nil {
		writeError(c, rows.Err())
		return
	}
	ok(c, gin.H{"items": items})
}

func attendanceCreateShiftType(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p shiftTypeInput
	if !bind(c, &p) {
		return
	}
	if !validShiftType(&p) {
		fail(c, 400, "Kode satu huruf, nama, dan jam kerja yang valid wajib diisi. Shift off tidak boleh memiliki jam.")
		return
	}
	id := ksuid.New().String()
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(c, `INSERT INTO attendance_shift_types(id,code,name,start_time,end_time,is_off,created_by,updated_by) VALUES($1,$2,$3,NULLIF($4,'')::time,NULLIF($5,'')::time,$6,$7,$7)`, id, p.Code, p.Name, p.Start, p.End, p.Off, u.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			fail(c, 409, "Kode atau nama shift sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	after, _ := json.Marshal(p)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'attendance.shift_type_created','attendance','attendance_shift_type',$3,$4,$5)`, ksuid.New().String(), u.ID, id, after, "Shift type "+p.Code+" dibuat"); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "code": p.Code, "name": p.Name, "start": p.Start, "end": p.End, "off": p.Off, "version": 1})
}

func attendanceUpdateShiftType(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p shiftTypeInput
	if !bind(c, &p) {
		return
	}
	if !validShiftType(&p) {
		fail(c, 400, "Kode satu huruf, nama, dan jam kerja yang valid wajib diisi. Shift off tidak boleh memiliki jam.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var oldStart, oldEnd, oldCode, oldName string
	var oldOff bool
	var oldVersion int
	err = tx.QueryRowContext(c, `SELECT code,name,COALESCE(to_char(start_time,'HH24:MI'),''),COALESCE(to_char(end_time,'HH24:MI'),''),is_off,version FROM attendance_shift_types WHERE id=$1 FOR UPDATE`, c.Param("id")).Scan(&oldCode, &oldName, &oldStart, &oldEnd, &oldOff, &oldVersion)
	if err == sql.ErrNoRows {
		fail(c, 404, "Shift tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if oldCode != p.Code {
		fail(c, http.StatusConflict, "Kode shift tidak dapat diubah setelah dibuat karena template CSV dapat merujuk kode lama.")
		return
	}
	before, _ := json.Marshal(gin.H{"code": oldCode, "name": oldName, "start": oldStart, "end": oldEnd, "off": oldOff, "version": oldVersion})
	result, err := tx.ExecContext(c, `UPDATE attendance_shift_types SET name=$2,start_time=NULLIF($3,'')::time,end_time=NULLIF($4,'')::time,is_off=$5,updated_by=$6,updated_at=now(),version=version+1 WHERE id=$1`, c.Param("id"), p.Name, p.Start, p.End, p.Off, u.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			fail(c, 409, "Kode atau nama shift sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		fail(c, 404, "Shift tidak ditemukan.")
		return
	}
	after, _ := json.Marshal(gin.H{"code": p.Code, "name": p.Name, "start": p.Start, "end": p.End, "off": p.Off, "version": oldVersion + 1})
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'attendance.shift_type_updated','attendance','attendance_shift_type',$3,$4,$5,$6)`, ksuid.New().String(), u.ID, c.Param("id"), before, after, "Shift type "+p.Code+" diperbarui; berlaku untuk penugasan berikutnya"); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": c.Param("id"), "code": p.Code, "name": p.Name, "start": p.Start, "end": p.End, "off": p.Off, "version": oldVersion + 1})
}
