package routes

import (
	"database/sql"
	"encoding/json"
	"fmt"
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
	rows, err := a.DB.QueryContext(c, `SELECT p.id,p.branch_id,b.name,p.month_start::text,p.status,p.version,p.published_version,COALESCE(p.published_at::text,''),
 (SELECT count(*) FROM attendance_shifts s WHERE s.branch_id=p.branch_id AND s.work_date>=p.month_start AND s.work_date<(p.month_start+interval '1 month'))
 FROM attendance_shift_periods p JOIN branches b ON b.id=p.branch_id WHERE p.month_start=$1::date ORDER BY b.name`, month+"-01")
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, branch, name, start, status, published string
		var version, publishedVersion, count int
		if err = rows.Scan(&id, &branch, &name, &start, &status, &version, &publishedVersion, &published, &count); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, gin.H{"id": id, "branchId": branch, "branchName": name, "month": start[:7], "status": status, "version": version, "publishedVersion": publishedVersion, "shiftCount": count, "publishedAt": published})
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}

func attendancePublishPreview(c *gin.Context, a *auth.Service) {
	var branch, branchName, month, status string
	var version, publishedVersion int
	err := a.DB.QueryRowContext(c, `SELECT p.branch_id,b.name,p.month_start::text,p.status,p.version,p.published_version FROM attendance_shift_periods p JOIN branches b ON b.id=p.branch_id WHERE p.id=$1`, c.Param("id")).Scan(&branch, &branchName, &month, &status, &version, &publishedVersion)
	if err == sql.ErrNoRows {
		fail(c, 404, "Periode tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	var employees, eligibleDates, missing, invalid, changed, attended int
	effExprPreview := effectiveBranchExpr("d", "day.work_date")
	err = a.DB.QueryRowContext(c, `WITH eligible AS (
	 SELECT u.id,day.work_date::date AS work_date FROM employee_directory d JOIN users u ON u.id=d.linked_user_id
	 CROSS JOIN LATERAL generate_series(GREATEST($2::date,$3::date,COALESCE(d.join_date,$2::date)),LEAST(($2::date+interval '1 month - 1 day')::date, COALESCE(d.resignation_date - interval '1 day', ($2::date+interval '1 month - 1 day')::date))::date,interval '1 day') day(work_date)
	 WHERE `+effExprPreview+`=$1 AND d.deleted_at IS NULL AND d.employment_status='Active' AND u.status='Active' AND NOT u.system_managed
	), changed AS (
	 SELECT s.employee_id,s.work_date FROM attendance_shifts s LEFT JOIN attendance_published_shifts old ON old.employee_id=s.employee_id AND old.work_date=s.work_date
	 WHERE s.branch_id=$1 AND s.work_date>=$2::date AND s.work_date<($2::date+interval '1 month')
	 AND (old.employee_id IS NULL OR (s.start_time,s.end_time,s.is_off) IS DISTINCT FROM (old.start_time,old.end_time,old.is_off))
	)
	 SELECT (SELECT count(DISTINCT id) FROM eligible),(SELECT count(*) FROM eligible),
	 (SELECT count(*) FROM eligible e WHERE NOT EXISTS(SELECT 1 FROM attendance_shifts s WHERE s.employee_id=e.id AND s.branch_id=$1 AND s.work_date=e.work_date)),
	 (SELECT count(*) FROM changed),
	 (SELECT count(*) FROM changed x WHERE EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=x.employee_id AND ev.work_date=x.work_date))`, branch, month, attendanceToday()).Scan(&employees, &eligibleDates, &missing, &changed, &attended)
	if err != nil {
		writeError(c, err)
		return
	}
	err = a.DB.QueryRowContext(c, `SELECT count(*) FROM attendance_shifts WHERE branch_id=$1 AND work_date>=$2::date AND work_date<($2::date+interval '1 month') AND ((is_off AND (start_time IS NOT NULL OR end_time IS NOT NULL)) OR (NOT is_off AND (start_time IS NULL OR end_time IS NULL OR end_time=start_time)))`, branch, month).Scan(&invalid)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": c.Param("id"), "branchId": branch, "branchName": branchName, "month": month[:7], "status": status, "version": version, "publishedVersion": publishedVersion, "employees": employees, "eligibleDates": eligibleDates, "missing": missing, "invalid": invalid, "changed": changed, "attended": attended, "canPublish": missing == 0 && invalid == 0 && eligibleDates > 0 && (status == "Draft" || version > publishedVersion)})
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
	var version, publishedVersion int
	err = tx.QueryRowContext(c, `SELECT branch_id,month_start::text,status,version,published_version FROM attendance_shift_periods WHERE id=$1 FOR UPDATE`, c.Param("id")).Scan(&branch, &month, &status, &version, &publishedVersion)
	if err == sql.ErrNoRows {
		fail(c, 404, "Periode tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if version != body.Version || (status == "Published" && version == publishedVersion) {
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
	effExprPublish := effectiveBranchExpr("d", "day.work_date")
	err = tx.QueryRowContext(c, `SELECT count(*) FROM employee_directory d JOIN users u ON u.id=d.linked_user_id
 CROSS JOIN LATERAL generate_series(GREATEST($2::date, $3::date, COALESCE(d.join_date, $2::date)),
   LEAST(($2::date + interval '1 month - 1 day')::date, COALESCE(d.resignation_date - interval '1 day', ($2::date + interval '1 month - 1 day')::date))::date, interval '1 day') AS day(work_date)
 WHERE `+effExprPublish+`=$1 AND d.deleted_at IS NULL AND d.employment_status='Active' AND u.status='Active' AND NOT u.system_managed
 AND EXISTS (SELECT 1 FROM branches b WHERE b.id=$1 AND b.status='Active' AND b.schedule_type='monthly')
 AND NOT EXISTS (SELECT 1 FROM attendance_shifts s WHERE s.employee_id=u.id AND s.branch_id=$1 AND s.work_date=day.work_date::date)`, branch, month, attendanceToday()).Scan(&missing)
	if err != nil {
		writeError(c, err)
		return
	}
	if missing > 0 {
		fail(c, 422, "Lengkapi semua shift yang wajib dijadwalkan sebelum publikasi.")
		return
	}
	var invalid int
	err = tx.QueryRowContext(c, `SELECT count(*) FROM attendance_shifts WHERE branch_id=$1 AND work_date>=$2::date AND work_date<($2::date+interval '1 month') AND ((is_off AND (start_time IS NOT NULL OR end_time IS NOT NULL)) OR (NOT is_off AND (start_time IS NULL OR end_time IS NULL OR end_time=start_time)))`, branch, month).Scan(&invalid)
	if err != nil {
		writeError(c, err)
		return
	}
	if invalid > 0 {
		fail(c, 422, "Ada shift dengan jam atau status Off tidak valid.")
		return
	}
	var changedCount, attendedChanges int
	err = tx.QueryRowContext(c, `SELECT count(*),count(*) FILTER (WHERE EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=s.employee_id AND ev.work_date=s.work_date)) FROM attendance_shifts s LEFT JOIN attendance_published_shifts old ON old.employee_id=s.employee_id AND old.work_date=s.work_date
	 WHERE s.branch_id=$1 AND s.work_date>=$2::date AND s.work_date<($2::date+interval '1 month')
	 AND (old.employee_id IS NULL OR (s.start_time,s.end_time,s.is_off) IS DISTINCT FROM (old.start_time,old.end_time,old.is_off))`, branch, month).Scan(&changedCount, &attendedChanges)
	if err != nil {
		writeError(c, err)
		return
	}
	// Preserve attended dates and discard their proposed draft changes in the same transaction.
	_, err = tx.ExecContext(c, `UPDATE attendance_shifts s SET start_time=old.start_time,end_time=old.end_time,is_off=old.is_off,version=s.version+1,updated_at=now()
	 FROM attendance_published_shifts old WHERE old.employee_id=s.employee_id AND old.work_date=s.work_date
	 AND s.branch_id=$1 AND s.work_date>=$2::date AND s.work_date<($2::date+interval '1 month')
	 AND EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=s.employee_id AND ev.work_date=s.work_date)
	 AND (s.start_time,s.end_time,s.is_off) IS DISTINCT FROM (old.start_time,old.end_time,old.is_off)`, branch, month)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `DELETE FROM attendance_shifts s WHERE s.branch_id=$1 AND s.work_date>=$2::date AND s.work_date<($2::date+interval '1 month')
	 AND NOT EXISTS(SELECT 1 FROM attendance_published_shifts old WHERE old.employee_id=s.employee_id AND old.work_date=s.work_date)
	 AND EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=s.employee_id AND ev.work_date=s.work_date)`, branch, month)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `DELETE FROM attendance_published_shifts old WHERE old.branch_id=$1 AND old.work_date>=$2::date AND old.work_date<($2::date+interval '1 month')
	 AND NOT EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=old.employee_id AND ev.work_date=old.work_date)`, branch, month)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO attendance_published_shifts SELECT s.* FROM attendance_shifts s WHERE s.branch_id=$1 AND s.work_date>=$2::date AND s.work_date<($2::date+interval '1 month') AND s.source<>'fixed'
	 AND NOT EXISTS(SELECT 1 FROM attendance_events ev WHERE ev.employee_id=s.employee_id AND ev.work_date=s.work_date)`, branch, month)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `UPDATE attendance_shift_periods SET status='Published',version=version+1,published_version=version+1,published_by=$2,published_at=now(),updated_at=now() WHERE id=$1`, c.Param("id"), actor.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	var branchName string
	_ = tx.QueryRowContext(c, `SELECT name FROM branches WHERE id=$1`, branch).Scan(&branchName)
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT md5($1||$5||s.employee_id),s.employee_id,'attendance_shift','Jadwal shift dipublikasi',$2,'/attendance'
 FROM attendance_shifts s WHERE s.branch_id=$3 AND s.work_date>=$4::date AND s.work_date<($4::date+interval '1 month')
 GROUP BY s.employee_id ON CONFLICT DO NOTHING`, c.Param("id"), "Jadwal shift branch "+branchName+" untuk periode "+month[:7]+" versi "+fmt.Sprint(version+1)+" sudah dipublikasi. Lihat jadwal Anda.", branch, month, fmt.Sprint(version+1))
	if err != nil {
		writeError(c, err)
		return
	}
	before, _ := json.Marshal(gin.H{"status": status, "draftVersion": version, "publishedVersion": publishedVersion, "branch": branchName, "month": month[:7]})
	after, _ := json.Marshal(gin.H{"status": "Published", "draftVersion": version + 1, "publishedVersion": version + 1, "branch": branchName, "month": month[:7], "shiftCount": count, "changedShifts": changedCount - attendedChanges, "skippedAttendedShifts": attendedChanges})
	summary := fmt.Sprintf("%s menerbitkan roster %s · %s: versi resmi %d → %d; %d shift berubah, %d perubahan dilewati karena sudah ada presensi.", actor.Name, branchName, month[:7], publishedVersion, version+1, changedCount-attendedChanges, attendedChanges)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'attendance.shift_published','attendance','attendance_shift_period',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, c.Param("id"), before, after, summary)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"status": "Published", "version": version + 1, "shiftCount": count, "skippedAttendedShifts": attendedChanges})
}
