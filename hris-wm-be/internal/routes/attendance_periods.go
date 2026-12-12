package routes

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

func attendancePeriods(c *gin.Context, a *auth.Service) {
	month, _, valid := attendanceRange(c)
	if !valid {
		return
	}
	items := []gin.H{}
	rows, err := a.DB.QueryContext(c, `SELECT p.id,p.branch_id,b.name,p.month_start::text,p.status,p.version,COALESCE(p.published_at::text,''),
 (SELECT count(*) FROM attendance_shifts s WHERE s.branch_id=p.branch_id AND s.work_date>=p.month_start AND s.work_date<(p.month_start+interval '1 month'))
 FROM attendance_shift_periods p JOIN branches b ON b.id=p.branch_id WHERE p.month_start=$1::date ORDER BY b.name`, month+"-01")
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, branch, name, start, status, published string
		var version, count int
		if err = rows.Scan(&id, &branch, &name, &start, &status, &version, &published, &count); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, gin.H{"id": id, "branchId": branch, "branchName": name, "month": start[:7], "status": status, "version": version, "shiftCount": count, "publishedAt": published})
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}

func attendancePublishPeriod(c *gin.Context, a *auth.Service) {
	actor, _ := current(c)
	var body struct {
		Version int `json:"version"`
	}
	if !bind(c, &body) {
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var branch, month, status string
	var version int
	err = tx.QueryRowContext(c, `SELECT branch_id,month_start::text,status,version FROM attendance_shift_periods WHERE id=$1 FOR UPDATE`, c.Param("id")).Scan(&branch, &month, &status, &version)
	if err == sql.ErrNoRows {
		fail(c, 404, "Periode tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Draft" || version != body.Version {
		fail(c, http.StatusConflict, "Periode telah berubah atau sudah dipublikasi.")
		return
	}
	var count int
	err = tx.QueryRowContext(c, `SELECT count(*) FROM attendance_shifts WHERE branch_id=$1 AND work_date>=$2::date AND work_date<($2::date+interval '1 month')`, branch, month).Scan(&count)
	if err != nil {
		writeError(c, err)
		return
	}
	if count == 0 {
		fail(c, 422, "Tambahkan shift sebelum publikasi.")
		return
	}
	var missing int
	err = tx.QueryRowContext(c, `SELECT count(*) FROM employee_directory d JOIN users u ON u.id=d.linked_user_id
 JOIN branches b ON b.id=d.branch_id AND b.status='Active' AND b.schedule_type='monthly'
 CROSS JOIN LATERAL generate_series(GREATEST($2::date, $3::date, COALESCE(d.join_date, $2::date)),
   ($2::date + interval '1 month - 1 day')::date, interval '1 day') AS day(work_date)
 WHERE d.branch_id=$1 AND d.deleted_at IS NULL AND d.employment_status='Active' AND u.status='Active' AND NOT u.system_managed
 AND NOT EXISTS (SELECT 1 FROM attendance_shifts s WHERE s.employee_id=u.id AND s.branch_id=$1 AND s.work_date=day.work_date::date)`, branch, month, attendanceToday()).Scan(&missing)
	if err != nil {
		writeError(c, err)
		return
	}
	if missing > 0 {
		fail(c, 422, "Lengkapi semua shift yang wajib dijadwalkan sebelum publikasi.")
		return
	}
	_, err = tx.ExecContext(c, `UPDATE attendance_shift_periods SET status='Published',version=version+1,published_by=$2,published_at=now(),updated_at=now() WHERE id=$1`, c.Param("id"), actor.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	var branchName string
	_ = tx.QueryRowContext(c, `SELECT name FROM branches WHERE id=$1`, branch).Scan(&branchName)
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||s.employee_id),s.employee_id,'attendance_shift','Jadwal shift dipublikasi',$2,'/attendance'
 FROM attendance_shifts s WHERE s.branch_id=$3 AND s.work_date>=$4::date AND s.work_date<($4::date+interval '1 month')
 GROUP BY s.employee_id ON CONFLICT DO NOTHING`, c.Param("id"), "Jadwal shift branch "+branchName+" untuk periode "+month[:7]+" sudah dipublikasi. Lihat jadwal Anda.", branch, month)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'attendance.shift_published','attendance','attendance_shift_period',$3,$4)`, ksuid.New().String(), actor.ID, c.Param("id"), auditDisplaySummary(actor.Name, "attendance.shift_published", "attendance_shift_period", c.Param("id"), "branch "+branchName+" periode "+month[:7], nil, nil))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"status": "Published", "version": version + 1, "shiftCount": count})
}
