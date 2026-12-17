package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
)

type account struct{ email, name, role, status, id string }

func main() {
	if err := localenv.Load(); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("APP_ENV") != "development" {
		log.Fatal("development seed is allowed only when APP_ENV=development")
	}
	password := os.Getenv("DEV_SEED_PASSWORD")
	if len(password) < 12 || len(password) > 72 {
		log.Fatal("DEV_SEED_PASSWORD must contain 12-72 bytes")
	}
	dsn, err := dbconfig.DSN()
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("database configuration invalid")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var name string
	if err = db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		log.Fatal("database unavailable")
	}
	if !strings.HasSuffix(strings.ToLower(name), "_dev") && !strings.HasSuffix(strings.ToLower(name), "_test") {
		log.Fatal("refusing to seed a database without _dev or _test suffix")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal("password hashing failed")
	}
	accounts := []account{
		{"employee@example.test", "QA Active Employee", "employee", "Active", "employee-active-dev"},
		{"inactive.employee@example.test", "QA Inactive Employee", "employee", "Inactive", "employee-inactive-dev"},
		{"hr@example.test", "QA HR Reviewer", "hr_staff", "Active", "hr-staff-dev"},
		{"ga@example.test", "QA GA Reviewer", "ga_staff", "Active", "ga-staff-dev"},
		{"manager@example.test", "QA Line Manager", "line_manager", "Active", "line-manager-dev"},
	}
	for _, a := range accounts {
		if err = insert(ctx, db, a, string(hash)); err != nil {
			log.Fatal(err)
		}
	}
	if err = seedAttendanceEmployees(ctx, db, string(hash)); err != nil {
		log.Fatal(err)
	}
	if err = seedWeGrow(ctx, db); err != nil {
		log.Fatal(err)
	}
	log.Printf("Development users ensured in %s. Remove DEV_SEED_PASSWORD from the environment.", name)
}

// seedAttendanceEmployees provides five active, linked directory users in one
// monthly branch. The fixture is deliberately separate from the general QA users.
func seedAttendanceEmployees(ctx context.Context, db *sql.DB, passwordHash string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil { return err }
	defer tx.Rollback()
	const branchID = "attendance-monthly-dev"
	if _, err = tx.ExecContext(ctx, `INSERT INTO branches(id,code,name,status,schedule_type)
	 VALUES($1,'ATTQA','QA Attendance Monthly','Active','monthly') ON CONFLICT(id) DO NOTHING`, branchID); err != nil { return err }
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("attendance-employee-%02d-dev", i)
		name := fmt.Sprintf("QA Attendance Employee %02d", i)
		email := fmt.Sprintf("attendance.employee%02d@example.test", i)
		code := fmt.Sprintf("ATT-QA-%02d", i)
		if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,name,email,branch_id,status)
		 VALUES($1,$2,$3,$4,'Active') ON CONFLICT(id) DO NOTHING`, id, name, email, branchID); err != nil { return err }
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_auth(user_id,password_hash)
		 VALUES($1,$2) ON CONFLICT(user_id) DO NOTHING`, id, passwordHash); err != nil { return err }
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role_id)
		 SELECT $1,id FROM roles WHERE role_key='employee' ON CONFLICT DO NOTHING`, id); err != nil { return err }
		if _, err = tx.ExecContext(ctx, `INSERT INTO employee_directory(id,linked_user_id,employee_code,full_name,email,department,branch_id,employment_status,join_date)
		 VALUES($1,$2,$3,$4,$5,'QA',$6,'Active',CURRENT_DATE)
		 ON CONFLICT(linked_user_id) DO NOTHING`, "directory-"+id, id, code, name, email, branchID); err != nil { return err }
	}
	return tx.Commit()
}

func seedWeGrow(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by)
 VALUES('wg-clock-in-streak','Clock In Streak','Do More','6-day streak','Automatic credit from six valid scheduled Clock In days; OFF days preserve the streak.','Attendance integration','Automatic','hr-staff-dev') ON CONFLICT(id) DO NOTHING`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by)
 VALUES('wg-clock-in-streak-v1','wg-clock-in-streak',1,10,'hr-staff-dev') ON CONFLICT(id) DO NOTHING`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by) VALUES('wg-weight-management','Weight Management','Be More','activity','Weight Management activity.','Upload evidence of the activity.','Manual','hr-staff-dev') ON CONFLICT (id) DO NOTHING`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES('wg-weight-management-v1','wg-weight-management',1,10,'hr-staff-dev') ON CONFLICT (id) DO NOTHING`); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM users WHERE id IN ('employee-active-dev','hr-staff-dev','ga-staff-dev','line-manager-dev','employee-inactive-dev') ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if len(ids) < 5 {
		return nil
	}
	seeds := []float64{120, 95, 70, 45, 25}
	for i, id := range ids {
		sid := fmt.Sprintf("wegrow-sample-%d", i+1)
		_, err = db.ExecContext(ctx, `INSERT INTO wegrow_submissions(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,evidence,idempotency_key) SELECT $1,'wg-weight-management','wg-weight-management-v1',$2,$3,10,$4,to_char(now(),'YYYY-MM'),'Approved · Points credited','[{"name":"sample-evidence.pdf","size":1024,"type":"application/pdf"}]',$1 ON CONFLICT(id) DO NOTHING`, sid, id, seeds[i]/10, seeds[i])
		if err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_by) VALUES($1,$2,$3,$3,'hr-staff-dev') ON CONFLICT (submission_id) DO UPDATE SET approved_seeds = EXCLUDED.approved_seeds WHERE wegrow_seed_credits.approved_seeds = 0`, sid, id, seeds[i])
		if err != nil {
			return err
		}
	}
	return nil
}
func insert(ctx context.Context, db *sql.DB, a account, passwordHash string) error {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`, a.email).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := a.id
	if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,name,email,status,created_at,updated_at) VALUES($1,$2,$3,$4,now(),now())`, id, a.name, a.email, a.status); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO user_auth(user_id,password_hash) VALUES($1,$2)`, id, passwordHash); err != nil {
		return err
	}
	if a.role != "superadmin" && a.role != "employee" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role_id,assigned_at) SELECT $1,id,now() FROM roles WHERE role_key='employee'`, id); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO user_roles(user_id,role_id,assigned_at) SELECT $1,id,now() FROM roles WHERE role_key=$2`, id, a.role)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("default role %q missing", a.role)
	}
	if err = tx.Commit(); err != nil {
		if strings.Contains(err.Error(), "23505") {
			return errors.New("development fixture already exists")
		}
		return err
	}
	return nil
}
