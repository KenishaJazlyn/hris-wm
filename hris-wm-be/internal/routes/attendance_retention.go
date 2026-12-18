package routes

import (
	"context"
	"database/sql"
	"log"
	"time"
)

const attendanceRetentionCheckInterval = 6 * time.Hour

// AttendanceRetentionResult reports how many rows were archived and deleted.
type AttendanceRetentionResult struct {
	CutoffDate       string
	EventsDeleted    int64
	CorrectionsDel   int64
	CorrectionEvDel  int64
}

// attendanceRetentionCutoff returns the first day of the month three full
// calendar months before now in Asia/Jakarta. Records with work_date strictly
// earlier than this date are archived and removed from active tables.
// Example: on 2026-12-18, cutoff is 2026-09-01 (keeps Sep, Oct, Nov, and Dec).
func attendanceRetentionCutoff(now time.Time) string {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}
	local := now.In(loc)
	cutoff := time.Date(local.Year(), local.Month()-3, 1, 0, 0, 0, 0, loc)
	return cutoff.Format("2006-01-02")
}

// RunAttendanceRetention periodically archives and deletes attendance logs and
// corrections older than three full calendar months.
func RunAttendanceRetention(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(attendanceRetentionCheckInterval)
	defer ticker.Stop()
	for {
		runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		res, err := ArchiveAndDeleteOldAttendance(runCtx, db, time.Now())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("attendance retention: %v", err)
		} else if res.EventsDeleted > 0 || res.CorrectionsDel > 0 || res.CorrectionEvDel > 0 {
			log.Printf(
				"attendance retention: cutoff=%s archived_deleted events=%d corrections=%d correction_events=%d",
				res.CutoffDate,
				res.EventsDeleted,
				res.CorrectionsDel,
				res.CorrectionEvDel,
			)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ArchiveAndDeleteOldAttendance atomically copies attendance logs and
// corrections with work_date < cutoff into archive tables and deletes them
// from the active tables. Shifts, shift periods, locations, and WeGrow streaks
// are intentionally left untouched.
func ArchiveAndDeleteOldAttendance(ctx context.Context, db *sql.DB, now time.Time) (AttendanceRetentionResult, error) {
	cutoff := attendanceRetentionCutoff(now)
	res := AttendanceRetentionResult{CutoffDate: cutoff}

	var due bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM attendance_events WHERE work_date < $1::date)
		    OR EXISTS(SELECT 1 FROM attendance_corrections WHERE work_date < $1::date)
	`, cutoff).Scan(&due)
	if err != nil {
		return res, err
	}
	if !due {
		return res, nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	// 1. Archive child correction events, corrections, and attendance events.
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO attendance_correction_events_archive (id, correction_id, actor_id, action, from_status, to_status, note, created_at)
		SELECT e.id, e.correction_id, e.actor_id, e.action, e.from_status, e.to_status, e.note, e.created_at
		FROM attendance_correction_events e
		JOIN attendance_corrections c ON c.id = e.correction_id
		WHERE c.work_date < $1::date
		ON CONFLICT (id) DO NOTHING
	`, cutoff); err != nil {
		return res, err
	}

	if _, err = tx.ExecContext(ctx, `
		INSERT INTO attendance_corrections_archive (id, employee_id, work_date, event_type, requested_time, reason, status, reviewer_id, review_note, reviewed_at, version, created_at)
		SELECT id, employee_id, work_date, event_type, requested_time, reason, status, reviewer_id, review_note, reviewed_at, version, created_at
		FROM attendance_corrections
		WHERE work_date < $1::date
		ON CONFLICT (id) DO NOTHING
	`, cutoff); err != nil {
		return res, err
	}

	if _, err = tx.ExecContext(ctx, `
		INSERT INTO attendance_events_archive (id, employee_id, work_date, event_type, occurred_at, branch_id, distance_m, accuracy_m, request_key)
		SELECT id, employee_id, work_date, event_type, occurred_at, branch_id, distance_m, accuracy_m, request_key
		FROM attendance_events
		WHERE work_date < $1::date
		ON CONFLICT (id) DO NOTHING
	`, cutoff); err != nil {
		return res, err
	}

	// 2. Delete in FK-safe order (child correction events before parent corrections).
	rEv, err := tx.ExecContext(ctx, `
		DELETE FROM attendance_correction_events e
		USING attendance_corrections c
		WHERE e.correction_id = c.id AND c.work_date < $1::date
	`, cutoff)
	if err != nil {
		return res, err
	}
	res.CorrectionEvDel, _ = rEv.RowsAffected()

	rCor, err := tx.ExecContext(ctx, `DELETE FROM attendance_corrections WHERE work_date < $1::date`, cutoff)
	if err != nil {
		return res, err
	}
	res.CorrectionsDel, _ = rCor.RowsAffected()

	rAtt, err := tx.ExecContext(ctx, `DELETE FROM attendance_events WHERE work_date < $1::date`, cutoff)
	if err != nil {
		return res, err
	}
	res.EventsDeleted, _ = rAtt.RowsAffected()

	if err = tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}
