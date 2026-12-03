package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
)

func main() {
	if err := localenv.Load(); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down" && os.Args[1] != "version") {
		log.Fatal("usage: go run ./cmd/migrate {up|down|version}")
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		log.Fatalf("database unavailable: %v", err)
	}
	if os.Args[1] == "up" {
		err = up(ctx, db)
	} else if os.Args[1] == "down" {
		err = down(ctx, db)
	} else {
		err = version(ctx, db)
	}
	if err != nil {
		log.Fatal(err)
	}
}
func files() ([]string, error) {
	f, err := filepath.Glob(filepath.Join("migrations", "*_*.up.sql"))
	sort.Strings(f)
	return f, err
}
func ensure(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`)
	return err
}
func up(ctx context.Context, db *sql.DB) error {
	if err := ensure(ctx, db); err != nil {
		return err
	}
	fs, err := files()
	if err != nil {
		return err
	}
	for _, file := range fs {
		v := strings.TrimSuffix(filepath.Base(file), ".up.sql")
		var exists bool
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, v).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sqlBytes, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(sqlBytes)); err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES($1)`, v)
		}
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s failed: %w", v, err)
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		fmt.Println("applied", v)
	}
	return nil
}
func down(ctx context.Context, db *sql.DB) error {
	if err := ensure(ctx, db); err != nil {
		return err
	}
	var v string
	err := db.QueryRowContext(ctx, `SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&v)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	file := filepath.Join("migrations", v+".down.sql")
	sqlBytes, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, string(sqlBytes)); err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version=$1`, v)
	}
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("rollback %s failed: %w", v, err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	fmt.Println("rolled back", v)
	return nil
}
func version(ctx context.Context, db *sql.DB) error {
	if err := ensure(ctx, db); err != nil {
		return err
	}
	var v string
	err := db.QueryRowContext(ctx, `SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&v)
	if err == sql.ErrNoRows {
		fmt.Println("no migrations applied")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Println(v)
	return nil
}
