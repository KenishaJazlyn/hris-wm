package routes

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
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
	admin := secured.Group("/admin")
	admin.Use(requirePermission(a, "user.manage"))
	admin.GET("/users", func(c *gin.Context) { listUsers(c, a) })
	admin.POST("/users", func(c *gin.Context) { createUser(c, a) })
	admin.GET("/users/:id", func(c *gin.Context) { getUser(c, a, c.Param("id")) })
	admin.PATCH("/users/:id", func(c *gin.Context) { updateUser(c, a, c.Param("id")) })
	admin.POST("/users/:id/activate", func(c *gin.Context) { setUserStatus(c, a, c.Param("id"), "Active") })
	admin.POST("/users/:id/deactivate", func(c *gin.Context) { setUserStatus(c, a, c.Param("id"), "Inactive") })
	admin.PUT("/users/:id/roles", func(c *gin.Context) { setUserRoles(c, a, c.Param("id")) })
	admin.GET("/roles", func(c *gin.Context) { listRoles(c, a) })
	admin.GET("/audit-events", func(c *gin.Context) { listAudit(c, a) })
	return r
}

type adminUser struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Email         string   `json:"email"`
	Department    string   `json:"department"`
	BranchID      *string  `json:"branchId"`
	Status        string   `json:"status"`
	SystemManaged bool     `json:"systemManaged"`
	Roles         []string `json:"roles"`
}

func requirePermission(a *auth.Service, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, permission) {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		c.Next()
	}
}
func scanAdminUser(c *gin.Context, a *auth.Service, id string) (adminUser, error) {
	u := adminUser{Roles: []string{}}
	err := a.DB.QueryRowContext(c, `SELECT id,name,email,COALESCE(department,''),branch_id,status,system_managed FROM users WHERE id=$1`, id).Scan(&u.ID, &u.Name, &u.Email, &u.Department, &u.BranchID, &u.Status, &u.SystemManaged)
	if err != nil {
		return u, err
	}
	rows, err := a.DB.QueryContext(c, `SELECT r.role_key FROM roles r JOIN user_roles ur ON ur.role_id=r.id WHERE ur.user_id=$1 ORDER BY r.role_key`, id)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return u, err
		}
		u.Roles = append(u.Roles, role)
	}
	return u, rows.Err()
}
func listUsers(c *gin.Context, a *auth.Service) {
	q := strings.TrimSpace(c.Query("q"))
	status := strings.TrimSpace(c.Query("status"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if limit < 1 || limit > 100 {
		limit = 25
	}
	like := "%" + strings.ToLower(q) + "%"
	args := []any{like}
	where := "WHERE (lower(name) LIKE $1 OR lower(email) LIKE $1)"
	if status != "" {
		args = append(args, status)
		where += " AND status=$" + strconv.Itoa(len(args))
	}
	var total int
	if err := a.DB.QueryRowContext(c, "SELECT count(*) FROM users "+where, args...).Scan(&total); err != nil {
		writeError(c, err)
		return
	}
	rows, err := a.DB.QueryContext(c, "SELECT id FROM users "+where+" ORDER BY name LIMIT $"+strconv.Itoa(len(args)+1)+" OFFSET $"+strconv.Itoa(len(args)+2), append(args, limit, (page-1)*limit)...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []adminUser{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			u, e := scanAdminUser(c, a, id)
			if e != nil {
				writeError(c, e)
				return
			}
			items = append(items, u)
		}
	}
	ok(c, gin.H{"items": items, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}})
}
func getUser(c *gin.Context, a *auth.Service, id string) {
	u, err := scanAdminUser(c, a, id)
	if err != nil {
		if err == sql.ErrNoRows {
			fail(c, 404, "User tidak ditemukan.")
			return
		}
		writeError(c, err)
		return
	}
	ok(c, u)
}
func createUser(c *gin.Context, a *auth.Service) {
	var p struct {
		Name       string   `json:"name"`
		Email      string   `json:"email"`
		Department string   `json:"department"`
		BranchID   *string  `json:"branchId"`
		Roles      []string `json:"roles"`
	}
	if !bind(c, &p) {
		return
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	if p.Name == "" || p.Email == "" || !strings.Contains(p.Email, "@") {
		fail(c, 400, "Nama dan email valid wajib diisi.")
		return
	}
	id := ksuid.New().String()
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(c, `INSERT INTO users(id,name,email,department,branch_id,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'Active',now(),now())`, id, p.Name, p.Email, p.Department, p.BranchID)
	if err != nil {
		if strings.Contains(err.Error(), "users_email_normalized_uq") {
			fail(c, 409, "Email sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE role_key='employee'`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = assignRolesTx(c, tx, id, p.Roles); err != nil {
		fail(c, 400, err.Error())
		return
	}
	actor, _ := current(c)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'user.created','user',$3,$4)`, ksuid.New().String(), actor.ID, id, p.Email)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	u, _ := scanAdminUser(c, a, id)
	c.JSON(201, envelope{201, "Created", u, nil})
}
func updateUser(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name       *string `json:"name"`
		Email      *string `json:"email"`
		Department *string `json:"department"`
		BranchID   *string `json:"branchId"`
	}
	if !bind(c, &p) {
		return
	}
	var managed bool
	if err := a.DB.QueryRowContext(c, `SELECT system_managed FROM users WHERE id=$1`, id).Scan(&managed); err != nil {
		fail(c, 404, "User tidak ditemukan.")
		return
	}
	if managed {
		fail(c, 409, "User system-managed tidak dapat diubah.")
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE users SET name=COALESCE($2,name),email=COALESCE(lower($3),email),department=COALESCE($4,department),branch_id=COALESCE($5,branch_id),updated_at=now() WHERE id=$1`, id, p.Name, p.Email, p.Department, p.BranchID)
	if err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'user.updated','user',$3,'profile updated')`, ksuid.New().String(), actor.ID, id)
	u, _ := scanAdminUser(c, a, id)
	ok(c, u)
}
func setUserStatus(c *gin.Context, a *auth.Service, id, status string) {
	var managed bool
	if err := a.DB.QueryRowContext(c, `SELECT system_managed FROM users WHERE id=$1`, id).Scan(&managed); err != nil {
		fail(c, 404, "User tidak ditemukan.")
		return
	}
	if managed {
		fail(c, 409, "User system-managed tidak dapat dinonaktifkan.")
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE users SET status=$2,updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,$3,'user',$4,$5)`, ksuid.New().String(), actor.ID, "user.status_changed", id, status)
	u, _ := scanAdminUser(c, a, id)
	ok(c, u)
}
func assignRolesTx(c *gin.Context, tx *sql.Tx, id string, roles []string) error {
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" || role == "superadmin" {
			return errors.New("role tidak valid")
		}
		var n int
		if err := tx.QueryRowContext(c, `SELECT count(*) FROM roles WHERE role_key=$1 AND is_assignable=true`, role).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("role %q tidak tersedia", role)
		}
		if _, err := tx.ExecContext(c, `INSERT INTO user_roles(user_id,role_id) SELECT $1,id FROM roles WHERE role_key=$2 ON CONFLICT DO NOTHING`, id, role); err != nil {
			return err
		}
	}
	return nil
}
func setUserRoles(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Roles []string `json:"roles"`
	}
	if !bind(c, &p) {
		return
	}
	var managed bool
	if err := a.DB.QueryRowContext(c, `SELECT system_managed FROM users WHERE id=$1`, id).Scan(&managed); err != nil {
		fail(c, 404, "User tidak ditemukan.")
		return
	}
	if managed {
		fail(c, 409, "Role user system-managed tidak dapat diubah.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	if err = assignRolesTx(c, tx, id, p.Roles); err != nil {
		fail(c, 400, err.Error())
		return
	}
	_, err = tx.ExecContext(c, `DELETE FROM user_roles WHERE user_id=$1 AND role_id<>(SELECT id FROM roles WHERE role_key='employee')`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = assignRolesTx(c, tx, id, p.Roles); err != nil {
		fail(c, 400, err.Error())
		return
	}
	actor, _ := current(c)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'user.roles_changed','user',$3,'roles updated')`, ksuid.New().String(), actor.ID, id)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	u, _ := scanAdminUser(c, a, id)
	ok(c, u)
}
func listRoles(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT id,role_key,name,description,is_system_default,is_assignable FROM roles ORDER BY is_system_default DESC,name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, key, name, desc string
		var sys, assign bool
		if rows.Scan(&id, &key, &name, &desc, &sys, &assign) != nil {
			continue
		}
		items = append(items, gin.H{"id": id, "key": key, "name": name, "description": desc, "systemDefault": sys, "assignable": assign})
	}
	ok(c, items)
}
func listAudit(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT id,action,target_type,target_id,summary,created_at FROM audit_events ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, action, typ, target, summary string
		var at time.Time
		if rows.Scan(&id, &action, &typ, &target, &summary, &at) != nil {
			continue
		}
		items = append(items, gin.H{"id": id, "action": action, "targetType": typ, "targetId": target, "summary": summary, "createdAt": at})
	}
	ok(c, items)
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
