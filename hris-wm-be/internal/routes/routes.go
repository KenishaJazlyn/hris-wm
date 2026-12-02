package routes

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"hris-wm-be/internal/auth"
)

type envelope struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Error   any    `json:"error"`
}

func ok(c *gin.Context, data any) { c.JSON(200, envelope{200, "OK", data, nil}) }
func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, envelope{status, message, nil, gin.H{"message": message}})
}
func New(a *auth.Service, origins []string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), cors(origins))
	r.GET("/v1/health", func(c *gin.Context) {
		if err := a.Health(c.Request.Context()); err != nil {
			fail(c, 503, "Backend belum siap.")
			return
		}
		ok(c, gin.H{"ready": true})
	})
	r.POST("/v1/auth/login", func(c *gin.Context) {
		var p struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !bind(c, &p) {
			return
		}
		tokens, err := a.Login(c.Request.Context(), p.Email, p.Password)
		if err != nil {
			writeError(c, err)
			return
		}
		ok(c, tokens)
	})
	r.POST("/v1/auth/refresh", func(c *gin.Context) {
		var p struct {
			RefreshToken string `json:"refreshToken"`
		}
		if !bind(c, &p) {
			return
		}
		tokens, err := a.Refresh(c.Request.Context(), p.RefreshToken)
		if err != nil {
			writeError(c, err)
			return
		}
		ok(c, tokens)
	})
	r.POST("/v1/auth/logout", func(c *gin.Context) {
		var p struct {
			RefreshToken string `json:"refreshToken"`
		}
		if !bind(c, &p) {
			return
		}
		if err := a.Logout(c.Request.Context(), p.RefreshToken); err != nil {
			writeError(c, err)
			return
		}
		ok(c, nil)
	})
	secured := r.Group("/v1")
	secured.Use(requireAuth(a))
	secured.GET("/auth/session", func(c *gin.Context) { u, _ := current(c); ok(c, u) })
	secured.GET("/me", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "profile.read_self") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		ok(c, u)
	})
	secured.GET("/home", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "home.view") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		services := []gin.H{}
		if a.Can(u, "employee.services.read") {
			services = []gin.H{{"key": "manpower", "label": "Manpower Request"}, {"key": "loan", "label": "Employee Loan"}, {"key": "ga", "label": "General Affairs Request"}, {"key": "idp", "label": "Individual Development Plan"}, {"key": "legal", "label": "Legal Request"}}
		}
		ok(c, gin.H{"services": services, "weGrow": gin.H{"available": false, "message": "Ringkasan WeGrow tersedia saat modul WeGrow diaktifkan."}})
	})
	secured.GET("/my-requests", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "requests.read_own") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		ok(c, gin.H{"items": []any{}, "pagination": gin.H{"page": 1, "limit": 25, "totalItems": 0, "totalPages": 0}, "filters": gin.H{"status": "", "q": ""}})
	})
	return r
}
func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(c, 400, "Payload JSON tidak valid.")
		return false
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		fail(c, 400, "Payload harus satu objek JSON.")
		return false
	}
	return true
}
func requireAuth(a *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := a.TokenFrom(c.GetHeader("Authorization"))
		if raw == "" {
			fail(c, 401, "Silakan login.")
			return
		}
		u, err := a.Verify(c.Request.Context(), raw)
		if err != nil {
			writeError(c, err)
			return
		}
		if !a.Can(u, "workspace.access") {
			fail(c, 403, "Akses workspace tidak diizinkan.")
			return
		}
		c.Set("currentUser", u)
		c.Next()
	}
}
func current(c *gin.Context) (auth.User, bool) {
	v, ok := c.Get("currentUser")
	if !ok {
		return auth.User{}, false
	}
	u, ok := v.(auth.User)
	return u, ok
}
func writeError(c *gin.Context, err error) {
	var api auth.APIError
	if errors.As(err, &api) {
		fail(c, api.Status, api.Message)
		return
	}
	log.Printf("internal error: method=%s path=%s error=%v", c.Request.Method, c.Request.URL.Path, err)
	fail(c, 500, "Permintaan gagal. Coba lagi.")
}
func cors(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		o := c.GetHeader("Origin")
		if o != "" {
			allowed := false
			for _, v := range origins {
				if strings.TrimSpace(v) == o {
					allowed = true
					break
				}
			}
			if !allowed {
				fail(c, 403, "Origin tidak diizinkan.")
				return
			}
			c.Header("Access-Control-Allow-Origin", o)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(204)
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
