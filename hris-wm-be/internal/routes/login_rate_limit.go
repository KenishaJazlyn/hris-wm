package routes

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const loginLimit = 10
const loginWindow = 15 * time.Minute

// Use the socket peer, not caller-supplied forwarding headers.
func loginClientHash(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	sum := sha256.Sum256([]byte(host))
	return hex.EncodeToString(sum[:])
}

func limitLogin(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var attempts int
		var expires time.Time
		err := db.QueryRowContext(c, `INSERT INTO login_rate_limits(client_hash,attempts,window_expires_at)
			VALUES($1,1,now()+interval '15 minutes')
			ON CONFLICT(client_hash) DO UPDATE SET
			attempts=CASE WHEN login_rate_limits.window_expires_at<=now() THEN 1 ELSE login_rate_limits.attempts+1 END,
			window_expires_at=CASE WHEN login_rate_limits.window_expires_at<=now() THEN now()+interval '15 minutes' ELSE login_rate_limits.window_expires_at END
			RETURNING attempts,window_expires_at`, loginClientHash(c.Request.RemoteAddr)).Scan(&attempts, &expires)
		if err != nil {
			fail(c, http.StatusServiceUnavailable, "Login sementara tidak tersedia.")
			return
		}
		if attempts > loginLimit {
			seconds := int(time.Until(expires).Seconds()) + 1
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			fail(c, http.StatusTooManyRequests, "Terlalu banyak percobaan login. Coba lagi nanti.")
			return
		}
		c.Next()
	}
}
