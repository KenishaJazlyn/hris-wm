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
	"hris-wm-be/internal/localenv"
)

type account struct{ email, name, role string }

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
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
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
	accounts := []account{{"employee@example.test", "Demo Employee", "employee"}, {"hr@example.test", "Demo HR Reviewer", "hr_staff"}, {"ga@example.test", "Demo GA Reviewer", "ga_staff"}, {"manager@example.test", "Demo Line Manager", "line_manager"}}
	for _, a := range accounts {
		if err = insert(ctx, db, a, string(hash)); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("Development users ensured in %s. Remove DEV_SEED_PASSWORD from the environment.", name)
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
	id := strings.ReplaceAll(a.role, "_", "-") + "-dev"
	if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,name,email,status,created_at,updated_at) VALUES($1,$2,$3,'Active',now(),now())`, id, a.name, a.email); err != nil {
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
