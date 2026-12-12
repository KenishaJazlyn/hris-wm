package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/segmentio/ksuid"
)

type attendanceStreakDay struct {
	date       string
	off, valid bool
}

func attendanceStreakWindows(days []attendanceStreakDay, credited map[string]bool) [][]string {
	windows := [][]string{}
	work := []string{}
	var previous time.Time
	for _, d := range days {
		current, _ := time.Parse("2006-01-02", d.date)
		if !previous.IsZero() && current.Sub(previous) > 24*time.Hour {
			work = nil
		}
		previous = current
		if credited[d.date] {
			work = nil
			continue
		}
		if d.off {
			continue
		}
		if !d.valid {
			work = nil
			continue
		}
		work = append(work, d.date)
		if len(work) == 6 {
			windows = append(windows, append([]string(nil), work...))
			work = nil
		}
	}
	return windows
}

// awardAttendanceStreaks runs inside the clock/correction transaction.
// The user row lock serializes concurrent clock and correction awards.
func awardAttendanceStreaks(ctx context.Context, tx *sql.Tx, ownerID string) (int, error) {
	var locked string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, ownerID).Scan(&locked); err != nil {
		return 0, err
	}
	var ruleID, systemID string
	var rate float64
	err := tx.QueryRowContext(ctx, `SELECT rv.id,rv.seeds_rate,COALESCE((SELECT id FROM users WHERE system_managed=true ORDER BY id LIMIT 1),a.created_by) FROM wegrow_activities a
 JOIN LATERAL (SELECT id,seeds_rate FROM wegrow_rule_versions WHERE activity_id=a.id ORDER BY version DESC LIMIT 1) rv ON true
 WHERE a.id='wg-clock-in-streak' AND a.active AND a.mode='Automatic' AND a.created_by IS NOT NULL`).Scan(&ruleID, &rate, &systemID)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	credited := map[string]bool{}
	existing, err := tx.QueryContext(ctx, `SELECT last_work_date::text FROM attendance_wegrow_streaks WHERE owner_id=$1`, ownerID)
	if err != nil {
		return 0, err
	}
	for existing.Next() {
		var date string
		if err = existing.Scan(&date); err != nil {
			existing.Close()
			return 0, err
		}
		credited[date] = true
	}
	if err = existing.Err(); err != nil {
		existing.Close()
		return 0, err
	}
	existing.Close()
	rows, err := tx.QueryContext(ctx, `SELECT s.work_date::text,s.is_off,
 EXISTS(SELECT 1 FROM attendance_events e WHERE e.employee_id=s.employee_id AND e.work_date=s.work_date AND e.event_type='IN') OR
 EXISTS(SELECT 1 FROM attendance_corrections x WHERE x.employee_id=s.employee_id AND x.work_date=s.work_date AND x.event_type='IN' AND x.status='Approved')
 FROM attendance_shifts s JOIN attendance_shift_periods p ON p.branch_id=s.branch_id AND p.month_start=date_trunc('month',s.work_date)::date AND p.status='Published'
 WHERE s.employee_id=$1 AND s.work_date<=$2::date ORDER BY s.work_date`, ownerID, attendanceToday())
	if err != nil {
		return 0, err
	}
	days := []attendanceStreakDay{}
	for rows.Next() {
		var d attendanceStreakDay
		if err = rows.Scan(&d.date, &d.off, &d.valid); err != nil {
			rows.Close()
			return 0, err
		}
		days = append(days, d)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	awarded := 0
	for _, work := range attendanceStreakWindows(days, credited) {
		first, last := work[0], work[5]
		var overlap bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM attendance_wegrow_streaks WHERE owner_id=$1 AND first_work_date<=$3::date AND last_work_date>=$2::date)`, ownerID, first, last).Scan(&overlap)
		if err != nil {
			return awarded, err
		}
		if overlap {
			continue
		}
		submissionID := ksuid.New().String()
		streakID := ksuid.New().String()
		evidence, _ := json.Marshal([]map[string]any{{"name": "Clock In attendance", "source": "attendance", "workDates": work}})
		note := fmt.Sprintf("Otomatis: enam hari kerja terjadwal dengan Clock In valid (%s sampai %s).", first, last)
		_, err = tx.ExecContext(ctx, `INSERT INTO wegrow_submissions(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,evidence,activity_details,note,idempotency_key)
 VALUES($1,'wg-clock-in-streak',$2,$3,1,$4,$4,$5,'Approved',$6::jsonb,$7,$7,$8)`, submissionID, ruleID, ownerID, rate, last[:7], string(evidence), note, "attendance-streak:"+last)
		if err != nil {
			return awarded, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'automatic_attendance_credit',NULL,'Approved',$4)`, ksuid.New().String(), submissionID, systemID, note)
		if err != nil {
			return awarded, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_by) VALUES($1,$2,$3,$3,$4)`, submissionID, ownerID, rate, systemID)
		if err != nil {
			return awarded, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO attendance_wegrow_streaks(id,owner_id,first_work_date,last_work_date,submission_id) VALUES($1,$2,$3,$4,$5)`, streakID, ownerID, first, last, submissionID)
		if err != nil {
			return awarded, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'wegrow_attendance','Clock In Streak tercapai',$3,'/wegrow')`, ksuid.New().String(), ownerID, note)
		if err != nil {
			return awarded, err
		}
		awarded++
	}
	return awarded, nil
}
