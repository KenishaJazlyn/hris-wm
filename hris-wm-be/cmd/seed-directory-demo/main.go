package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
)

func main() {
	if err := localenv.Load(); err != nil {
		log.Fatal("could not read local environment configuration")
	}
	if os.Getenv("APP_ENV") != "development" {
		log.Fatal("demo directory seed is allowed only when APP_ENV=development")
	}
	dsn, err := dbconfig.DSN()
	if err != nil {
		log.Fatal("database configuration is missing")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("database configuration is invalid")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		log.Fatal("database is unavailable; start the local development PostgreSQL instance and retry")
	}
	var databaseName string
	if err = db.QueryRowContext(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		log.Fatal("could not verify database name")
	}
	databaseName = strings.ToLower(databaseName)
	if !strings.HasSuffix(databaseName, "_dev") && !strings.HasSuffix(databaseName, "_test") {
		log.Fatal("refusing to seed a database without a _dev or _test suffix")
	}
	script, err := os.ReadFile("seeds/employee_directory_demo.sql")
	if err != nil {
		log.Fatal("could not read seeds/employee_directory_demo.sql; run this command from hris-wm-be")
	}
	if _, err = db.ExecContext(ctx, string(script)); err != nil {
		log.Fatalf("employee demo seed failed (transaction rolled back): %v", err)
	}
	fmt.Printf("Employee demo data seeded successfully in %s. Synthetic values are clearly marked as demo data.\n", databaseName)
}
