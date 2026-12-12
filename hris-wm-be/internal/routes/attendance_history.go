package routes

import (
	"database/sql"
	"time"

	"github.com/gin-gonic/gin"
	"hris-wm-be/internal/auth"
)

func attendanceCorrectionHistory(c *gin.Context, a *auth.Service) {
	actor, _ := current(c)
	var owner string
	err := a.DB.QueryRowContext(c, `SELECT employee_id FROM attendance_corrections WHERE id=$1`, c.Param("id")).Scan(&owner)
	if err == sql.ErrNoRows {
		fail(c, 404, "Koreksi tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if owner != actor.ID && !a.Can(actor, "attendance.review") {
		fail(c, 403, "Akses koreksi tidak diizinkan.")
		return
	}
	rows, err := a.DB.QueryContext(c, `SELECT e.id,e.action,COALESCE(e.from_status,''),e.to_status,e.note,e.created_at,u.name FROM attendance_correction_events e JOIN users u ON u.id=e.actor_id WHERE e.correction_id=$1 ORDER BY e.created_at,e.id`, c.Param("id"))
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, action, from, to, note, name string
		var at time.Time
		if err = rows.Scan(&id, &action, &from, &to, &note, &at, &name); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, gin.H{"id": id, "action": action, "fromStatus": from, "toStatus": to, "note": note, "actor": name, "createdAt": at})
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}
