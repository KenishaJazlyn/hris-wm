package dbconfig

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// DSN returns the PostgreSQL URL from the split DB_* variables.
// DATABASE_URL remains a backwards-compatible fallback for local development.
func DSN() (string, error) {
	if host := os.Getenv("DB_HOST"); host != "" {
		port := os.Getenv("DB_PORT")
		if port == "" {
			port = "5432"
		}
		name := os.Getenv("DB_NAME")
		user := os.Getenv("DB_USER")
		password := os.Getenv("DB_PASSWORD")
		if name == "" || user == "" {
			return "", fmt.Errorf("DB_NAME and DB_USER are required when DB_HOST is set")
		}
		sslMode := os.Getenv("DB_SSL_MODE")
		if sslMode == "" {
			sslMode = "disable"
		}
		return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=%s", url.QueryEscape(user), url.QueryEscape(password), host+":"+port, url.PathEscape(name), url.QueryEscape(sslMode)), nil
	}
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	return "", fmt.Errorf("DB_HOST/DB_NAME/DB_USER or DATABASE_URL is required")
}

func Port() int {
	port, _ := strconv.Atoi(os.Getenv("DB_PORT"))
	if port == 0 {
		return 5432
	}
	return port
}
