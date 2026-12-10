package routes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"math"
	"strings"
)

type branchSettings struct {
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	RadiusM      *int     `json:"radiusM"`
	ScheduleType *string  `json:"scheduleType"`
	FixedStart   *string  `json:"fixedStart"`
	FixedEnd     *string  `json:"fixedEnd"`
	FixedDays    *[]int   `json:"fixedDays"`
	Description  *string  `json:"description"`
}

func validateBranchSettings(p branchSettings, creating bool) string {
	locationCount := 0
	if p.Latitude != nil {
		locationCount++
	}
	if p.Longitude != nil {
		locationCount++
	}
	if p.RadiusM != nil {
		locationCount++
	}
	if creating && locationCount != 3 || !creating && locationCount != 0 && locationCount != 3 {
		return "Latitude, longitude, dan radius wajib diisi bersama."
	}
	if locationCount == 3 && (math.IsNaN(*p.Latitude) || math.IsNaN(*p.Longitude) || math.IsInf(*p.Latitude, 0) || math.IsInf(*p.Longitude, 0) || math.Abs(*p.Latitude) > 90 || math.Abs(*p.Longitude) > 180 || *p.RadiusM < 20 || *p.RadiusM > 2000) {
		return "Koordinat atau radius tidak valid (20–2000 meter)."
	}
	if creating && p.ScheduleType == nil {
		return "Pilih schedule type cabang."
	}
	if p.ScheduleType != nil && *p.ScheduleType != "monthly" && *p.ScheduleType != "fixed" {
		return "Schedule type tidak valid."
	}
	if p.ScheduleType != nil && *p.ScheduleType == "fixed" {
		if p.FixedStart == nil || p.FixedEnd == nil || p.FixedDays == nil || !attendanceTime(*p.FixedStart) || !attendanceTime(*p.FixedEnd) || len(*p.FixedDays) == 0 {
			return "Fixed Schedule memerlukan jam mulai, jam selesai, dan hari kerja."
		}
		seen := map[int]bool{}
		for _, day := range *p.FixedDays {
			if day < 0 || day > 6 || seen[day] {
				return "Hari kerja Fixed Schedule tidak valid."
			}
			seen[day] = true
		}
	}
	if p.Description != nil && len(strings.TrimSpace(*p.Description)) > 1000 {
		return "Keterangan maksimal 1000 karakter."
	}
	return ""
}

func saveBranchLocation(ctx context.Context, tx *sql.Tx, branchID, actorID string, p branchSettings) error {
	if p.Latitude == nil {
		return nil
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	secret := base64.RawURLEncoding.EncodeToString(token)
	_, err := tx.ExecContext(ctx, `INSERT INTO attendance_locations(branch_id,latitude,longitude,radius_m,qr_token,updated_by) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(branch_id) DO UPDATE SET latitude=EXCLUDED.latitude,longitude=EXCLUDED.longitude,radius_m=EXCLUDED.radius_m,updated_by=EXCLUDED.updated_by,updated_at=now()`, branchID, *p.Latitude, *p.Longitude, *p.RadiusM, secret, actorID)
	return err
}

func materializeFixedShifts(ctx context.Context, db *sql.DB, from, until, actorID string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by,source)
 SELECT 'fixed-'||md5(d.id||day.work_date::text),u.id,day.work_date,b.id,
 CASE WHEN extract(dow FROM day.work_date)::int=ANY(b.fixed_days) THEN b.fixed_start ELSE NULL END,
 CASE WHEN extract(dow FROM day.work_date)::int=ANY(b.fixed_days) THEN b.fixed_end ELSE NULL END,
 NOT (extract(dow FROM day.work_date)::int=ANY(b.fixed_days)),$3,'fixed'
 FROM branches b JOIN employee_directory d ON d.branch_id=b.id AND d.employment_status='Active' AND d.deleted_at IS NULL
 JOIN users u ON u.id=d.linked_user_id AND u.status='Active'
 CROSS JOIN LATERAL generate_series(GREATEST($1::date,b.fixed_effective_date),($2::date-interval '1 day')::date,interval '1 day') AS day(work_date)
 WHERE b.schedule_type='fixed' AND b.status='Active'
 ON CONFLICT(employee_id,work_date) DO UPDATE SET branch_id=EXCLUDED.branch_id,start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,updated_at=now(),version=attendance_shifts.version+1
 WHERE attendance_shifts.source='fixed' AND attendance_shifts.work_date>=CURRENT_DATE AND (attendance_shifts.branch_id,attendance_shifts.start_time,attendance_shifts.end_time,attendance_shifts.is_off) IS DISTINCT FROM (EXCLUDED.branch_id,EXCLUDED.start_time,EXCLUDED.end_time,EXCLUDED.is_off)`, from, until, actorID)
	return err
}
