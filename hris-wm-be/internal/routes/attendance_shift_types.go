package routes

import (
	"database/sql"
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
}

func validShiftType(p *shiftTypeInput) bool {
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	if !regexp.MustCompile(`^[A-Z]$`).MatchString(p.Code) || p.Code == "M" || p.Code == "A" || p.Code == "O" || len(p.Name) == 0 || len(p.Name) > 45 {
		return false
	}
	start, e1 := time.Parse("15:04", p.Start)
	end, e2 := time.Parse("15:04", p.End)
	return e1 == nil && e2 == nil && end.After(start)
}

func attendanceShiftTypes(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT t.id,t.code,t.name,to_char(t.start_time,'HH24:MI'),to_char(t.end_time,'HH24:MI'),EXISTS(SELECT 1 FROM attendance_shifts s WHERE s.start_time=t.start_time AND s.end_time=t.end_time) FROM attendance_shift_types t ORDER BY t.code`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, start, end string
		var locked bool
		if rows.Scan(&id, &code, &name, &start, &end, &locked) != nil {
			fail(c, 500, "Gagal membaca katalog shift.")
			return
		}
		items = append(items, gin.H{"id": id, "code": code, "name": name, "start": start, "end": end, "locked": locked})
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
		fail(c, 400, "Kode satu huruf selain M/A/O, nama, dan rentang jam yang valid wajib diisi.")
		return
	}
	id := ksuid.New().String()
	_, err := a.DB.ExecContext(c, `INSERT INTO attendance_shift_types(id,code,name,start_time,end_time,created_by,updated_by) VALUES($1,$2,$3,$4,$5,$6,$6)`, id, p.Code, p.Name, p.Start, p.End, u.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			fail(c, 409, "Kode atau nama shift sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "code": p.Code, "name": p.Name, "start": p.Start, "end": p.End, "locked": false})
}

func attendanceUpdateShiftType(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p shiftTypeInput
	if !bind(c, &p) {
		return
	}
	if !validShiftType(&p) {
		fail(c, 400, "Kode satu huruf selain M/A/O, nama, dan rentang jam yang valid wajib diisi.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var oldStart, oldEnd string
	err = tx.QueryRowContext(c, `SELECT to_char(start_time,'HH24:MI'),to_char(end_time,'HH24:MI') FROM attendance_shift_types WHERE id=$1 FOR UPDATE`, c.Param("id")).Scan(&oldStart, &oldEnd)
	if err == sql.ErrNoRows {
		fail(c, 404, "Shift tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	var locked bool
	err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM attendance_shifts WHERE start_time=$1::time AND end_time=$2::time)`, oldStart, oldEnd).Scan(&locked)
	if err != nil {
		writeError(c, err)
		return
	}
	if locked {
		fail(c, http.StatusConflict, "Shift sudah dipakai pada jadwal dan tidak dapat diubah.")
		return
	}
	result, err := tx.ExecContext(c, `UPDATE attendance_shift_types SET code=$2,name=$3,start_time=$4,end_time=$5,updated_by=$6,updated_at=now() WHERE id=$1`, c.Param("id"), p.Code, p.Name, p.Start, p.End, u.ID)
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
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": c.Param("id"), "code": p.Code, "name": p.Name, "start": p.Start, "end": p.End, "locked": false})
}
