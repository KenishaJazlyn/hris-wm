package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"hris-wm-be/internal/auth"
	"hris-wm-be/internal/dbconfig"
	"hris-wm-be/internal/localenv"
	"hris-wm-be/internal/routes"
	"hris-wm-be/internal/storage"
)

func main() {
	if err := localenv.Load(); err != nil {
		log.Fatal(err)
	}
	dsn, err := dbconfig.DSN()
	secret := os.Getenv("JWT_SECRET")
	if err != nil || len(secret) < 32 {
		log.Fatal("database configuration and JWT_SECRET (at least 32 characters) are required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("database configuration invalid")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatal("database unavailable")
	}
	allowedOrigins := strings.FieldsFunc(os.Getenv("CORS_ALLOWED_ORIGINS"), func(r rune) bool { return r == ',' })
	service := auth.New(db, secret)
	service.Storage, err = storage.NewFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	router := routes.New(service, allowedOrigins)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	go routes.RunEmployeeTransitions(workerCtx, db)
	go routes.RunAttendanceRetention(workerCtx, db)
	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:5202"
	}
	server := &http.Server{Addr: addr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 0, IdleTimeout: 60 * time.Second}
	log.Printf("HRIS WM API listening on %s", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("API server failed")
	}
}

func init() { gin.SetMode(gin.ReleaseMode) }
