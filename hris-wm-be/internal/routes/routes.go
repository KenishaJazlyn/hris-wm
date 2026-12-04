package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

var notificationHub = struct {
	sync.Mutex
	clients map[chan string]struct{}
}{clients: map[chan string]struct{}{}}

func broadcastNotification() {
	notificationHub.Lock()
	defer notificationHub.Unlock()
	for client := range notificationHub.clients {
		select {
		case client <- "notification":
		default:
		}
	}
}

func notificationStream(c *gin.Context, a *auth.Service) {
	if _, ok := current(c); !ok {
		return
	}
	client := make(chan string, 1)
	notificationHub.Lock()
	notificationHub.clients[client] = struct{}{}
	notificationHub.Unlock()
	defer func() {
		notificationHub.Lock()
		delete(notificationHub.clients, client)
		close(client)
		notificationHub.Unlock()
	}()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Stream(func(w io.Writer) bool {
		select {
		case event := <-client:
			fmt.Fprintf(w, "event: %s\ndata: {}\n\n", event)
			return true
		case <-c.Request.Context().Done():
			return false
		}
	})
}

func ok(c *gin.Context, data any) { c.JSON(200, envelope{200, "OK", data, nil}) }
func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, envelope{status, message, nil, gin.H{"message": message}})
}
func New(a *auth.Service, origins []string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), cors(origins))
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
		var approved, pending float64
		_ = a.DB.QueryRowContext(c, `SELECT COALESCE(SUM(CASE WHEN status='Approved' THEN potential_seeds ELSE 0 END),0),COALESCE(SUM(CASE WHEN status IN ('Pending','Need Revision') THEN potential_seeds ELSE 0 END),0) FROM wegrow_submissions WHERE owner_id=$1`, u.ID).Scan(&approved, &pending)
		ok(c, gin.H{"services": services, "weGrow": gin.H{"available": true, "approvedSeeds": approved, "pendingSeeds": pending, "message": "WeGrow aktif. Buka halaman WeGrow untuk aktivitas, Seeds, dan leaderboard."}})
	})
	secured.GET("/my-requests", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "requests.read_own") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		ok(c, gin.H{"items": []any{}, "pagination": gin.H{"page": 1, "limit": 25, "totalItems": 0, "totalPages": 0}, "filters": gin.H{"status": "", "q": ""}})
	})
	secured.GET("/branches", func(c *gin.Context) {
		rows, err := a.DB.QueryContext(c, `SELECT id,code,name FROM branches WHERE status='Active' ORDER BY name`)
		if err != nil {
			writeError(c, err)
			return
		}
		defer rows.Close()
		items := []gin.H{}
		for rows.Next() {
			var id, code, name string
			if rows.Scan(&id, &code, &name) == nil {
				items = append(items, gin.H{"id": id, "code": code, "name": name})
			}
		}
		ok(c, items)
	})
	secured.GET("/divisions", func(c *gin.Context) { listDivisions(c, a) })
	secured.GET("/admin/divisions", func(c *gin.Context) { listDivisions(c, a) })
	secured.GET("/directory/users", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "manpower.create") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		q := "%" + strings.ToLower(strings.TrimSpace(c.Query("q"))) + "%"
		rows, err := a.DB.QueryContext(c, `SELECT id,name,email FROM users WHERE status='Active' AND (lower(name) LIKE $1 OR lower(email) LIKE $1 OR lower(id) LIKE $1) ORDER BY name LIMIT 20`, q)
		if err != nil {
			writeError(c, err)
			return
		}
		defer rows.Close()
		items := []gin.H{}
		for rows.Next() {
			var id, name, email string
			if rows.Scan(&id, &name, &email) == nil {
				items = append(items, gin.H{"id": id, "name": name, "email": email})
			}
		}
		ok(c, items)
	})
	secured.GET("/admin/branches", func(c *gin.Context) { listBranches(c, a) })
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
	admin.POST("/roles", func(c *gin.Context) { createRole(c, a) })
	admin.PATCH("/roles/:id", func(c *gin.Context) { updateRole(c, a, c.Param("id")) })
	admin.GET("/permissions", func(c *gin.Context) { listPermissions(c, a) })
	admin.PUT("/roles/:id/permissions", func(c *gin.Context) { setRolePermissions(c, a, c.Param("id")) })
	admin.GET("/audit-events", func(c *gin.Context) { listAudit(c, a) })
	admin.POST("/divisions", func(c *gin.Context) { createDivision(c, a) })
	admin.PATCH("/divisions/:id", func(c *gin.Context) { updateDivision(c, a, c.Param("id")) })
	admin.POST("/branches", func(c *gin.Context) { createBranch(c, a) })
	admin.PATCH("/branches/:id", func(c *gin.Context) { updateBranch(c, a, c.Param("id")) })
	secured.GET("/manpower/requests", func(c *gin.Context) { listManpower(c, a) })
	secured.GET("/manpower/drafts", func(c *gin.Context) { listManpowerDrafts(c, a) })
	secured.GET("/notifications", func(c *gin.Context) { listNotifications(c, a) })
	secured.POST("/notifications/:id/read", func(c *gin.Context) {
		u, _ := current(c)
		res, err := a.DB.ExecContext(c, `UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE id=$1 AND user_id=$2`, c.Param("id"), u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			fail(c, 404, "Notifikasi tidak ditemukan.")
			return
		}
		ok(c, nil)
	})
	secured.POST("/notifications/read-all", func(c *gin.Context) {
		u, _ := current(c)
		if _, err := a.DB.ExecContext(c, `UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE user_id=$1`, u.ID); err != nil {
			writeError(c, err)
			return
		}
		ok(c, nil)
	})
	secured.GET("/ga/damage-types", func(c *gin.Context) { listGADamageTypes(c, a, false) })
	gaAdmin := secured.Group("/admin/ga/damage-types")
	gaAdmin.Use(requirePermission(a, "user.manage"))
	gaAdmin.GET("", func(c *gin.Context) { listGADamageTypes(c, a, true) })
	gaAdmin.POST("", func(c *gin.Context) { createGADamageType(c, a) })
	gaAdmin.PATCH("/:id", func(c *gin.Context) { updateGADamageType(c, a, c.Param("id")) })
	secured.GET("/ga/requests/:id/attachments/:attachmentId", func(c *gin.Context) { getGAAttachment(c, a, c.Param("id"), c.Param("attachmentId")) })
	secured.GET("/notifications/stream", func(c *gin.Context) { notificationStream(c, a) })
	secured.POST("/manpower/requests", func(c *gin.Context) { createManpower(c, a) })
	secured.GET("/manpower/requests/:id", func(c *gin.Context) { getManpower(c, a, c.Param("id")) })
	secured.PATCH("/manpower/requests/:id", func(c *gin.Context) { updateManpower(c, a, c.Param("id")) })
	secured.POST("/manpower/requests/:id/submit", func(c *gin.Context) { submitManpower(c, a, c.Param("id")) })
	secured.POST("/manpower/requests/:id/approval-actions", func(c *gin.Context) { manpowerApproval(c, a, c.Param("id")) })
	secured.POST("/manpower/requests/:id/recruitment-actions", func(c *gin.Context) { manpowerRecruitment(c, a, c.Param("id")) })
	registerGARoutes(secured, a)
	secured.GET("/wegrow/activities", func(c *gin.Context) { wegrowActivities(c, a) })
	secured.POST("/wegrow/activities", func(c *gin.Context) { wegrowCreateActivity(c, a) })
	secured.PATCH("/wegrow/activities/:id", func(c *gin.Context) { wegrowUpdateActivity(c, a, c.Param("id")) })
	secured.GET("/wegrow/submissions", func(c *gin.Context) { wegrowSubmissions(c, a) })
	secured.POST("/wegrow/submissions", func(c *gin.Context) { wegrowCreateSubmission(c, a) })
	secured.POST("/wegrow/evidence", func(c *gin.Context) { wegrowUploadEvidence(c, a) })
	secured.GET("/wegrow/submissions/:id", func(c *gin.Context) { wegrowSubmission(c, a, c.Param("id")) })
	secured.POST("/wegrow/submissions/:id/approve", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), "Approved") })
	secured.POST("/wegrow/submissions/:id/reject", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), "Rejected") })
	secured.POST("/wegrow/submissions/:id/request-revision", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), "Need Revision") })
	secured.GET("/wegrow/leaderboard", func(c *gin.Context) { wegrowLeaderboard(c, a) })
	secured.GET("/wegrow/cutoff", func(c *gin.Context) { wegrowCutoff(c, a) })
	secured.PATCH("/wegrow/cutoff", func(c *gin.Context) { wegrowUpdateCutoff(c, a) })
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

type manpowerRequest struct {
	ID                      string     `json:"id"`
	RequestNumber           string     `json:"requestNumber"`
	OwnerID                 string     `json:"ownerId"`
	HiringManagerID         *string    `json:"hiringManagerId"`
	HiringManagerName       string     `json:"hiringManagerName"`
	GoogleMeetEmail         string     `json:"googleMeetEmail"`
	Division                string     `json:"division"`
	Position                string     `json:"position"`
	BranchID                *string    `json:"branchId"`
	Headcount               int        `json:"headcount"`
	JobType                 string     `json:"jobType"`
	Urgency                 string     `json:"urgency"`
	Reason                  string     `json:"reason"`
	RequiredQualification   string     `json:"requiredQualification"`
	AdditionalQualification string     `json:"additionalQualification"`
	Responsibility          string     `json:"responsibility"`
	ApprovalStatus          string     `json:"approvalStatus"`
	RecruitmentStatus       string     `json:"recruitmentStatus"`
	RecruitmentStage        string     `json:"recruitmentStage"`
	CloseReason             string     `json:"closeReason"`
	Version                 int        `json:"version"`
	SubmittedAt             *time.Time `json:"submittedAt"`
	UpdatedAt               time.Time  `json:"updatedAt"`
}

func scanManpower(c *gin.Context, a *auth.Service, id string) (manpowerRequest, error) {
	var m manpowerRequest
	err := a.DB.QueryRowContext(c, `SELECT m.id,m.request_number,m.owner_id,m.hiring_manager_id,u.name,m.google_meet_email,m.division,m.position,m.branch_id,m.headcount,m.job_type,m.urgency,m.reason,m.required_qualification,m.additional_qualification,m.responsibility,m.approval_status,m.recruitment_status,m.recruitment_stage,m.close_reason,m.version,m.submitted_at,m.updated_at FROM manpower_requests m JOIN users u ON u.id=m.hiring_manager_id WHERE m.id=$1`, id).Scan(&m.ID, &m.RequestNumber, &m.OwnerID, &m.HiringManagerID, &m.HiringManagerName, &m.GoogleMeetEmail, &m.Division, &m.Position, &m.BranchID, &m.Headcount, &m.JobType, &m.Urgency, &m.Reason, &m.RequiredQualification, &m.AdditionalQualification, &m.Responsibility, &m.ApprovalStatus, &m.RecruitmentStatus, &m.RecruitmentStage, &m.CloseReason, &m.Version, &m.SubmittedAt, &m.UpdatedAt)
	return m, err
}
func manpowerAllowed(a *auth.Service, u auth.User, m manpowerRequest, perm string) bool {
	return m.OwnerID == u.ID && a.Can(u, "manpower.read_own") || a.Can(u, perm)
}
func validateManpower(c *gin.Context, a *auth.Service, p manpowerRequest) error {
	if p.HiringManagerID == nil || strings.TrimSpace(p.HiringManagerName) == "" {
		return errors.New("hiring manager wajib dipilih")
	}
	if _, err := mail.ParseAddress(p.GoogleMeetEmail); err != nil {
		return errors.New("format email untuk undangan Google Meet tidak valid")
	}
	if p.Division == "" || p.Position == "" || p.BranchID == nil || p.Headcount < 1 || p.RequiredQualification == "" {
		return errors.New("divisi, posisi, cabang, headcount, dan kualifikasi wajib diisi")
	}
	var active bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1 AND status='Active')`, *p.BranchID).Scan(&active); err != nil || !active {
		return errors.New("cabang harus dipilih dari master cabang aktif")
	}
	switch p.JobType {
	case "Full-time", "Part-time", "Freelance", "Intern":
	default:
		return errors.New("tipe pekerjaan tidak valid")
	}
	switch p.Urgency {
	case "P0", "P1", "P2":
	default:
		return errors.New("urgensi tidak valid")
	}
	switch p.Reason {
	case "Additional", "Replacement":
	default:
		return errors.New("alasan kebutuhan tidak valid")
	}
	return nil
}
func listManpower(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	q := strings.TrimSpace(c.Query("q"))
	year := strings.TrimSpace(c.Query("year"))
	month := strings.TrimSpace(c.Query("month"))
	urgency := strings.TrimSpace(c.Query("urgency"))
	stage := strings.TrimSpace(c.Query("stage"))
	status := strings.TrimSpace(c.Query("status"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if limit < 1 || limit > 100 {
		limit = 25
	}
	log.Printf("manpower list filters q=%q year=%q month=%q urgency=%q stage=%q status=%q page=%d limit=%d", q, year, month, urgency, stage, status, page, limit)
	args := []any{"%" + strings.ToLower(q) + "%"}
	where := "WHERE approval_status <> 'Draft' AND (lower(position) LIKE $1 OR lower(request_number) LIKE $1 OR lower(division) LIKE $1 OR EXISTS(SELECT 1 FROM users hu WHERE hu.id=manpower_requests.hiring_manager_id AND lower(hu.name) LIKE $1))"
	add := func(condition string, value any) {
		args = append(args, value)
		where += " AND " + condition + " $" + strconv.Itoa(len(args))
	}
	if !a.Can(u, "manpower.read_queue") {
		args = append(args, u.ID)
		where += " AND owner_id=$" + strconv.Itoa(len(args))
	}
	if year != "" {
		add("EXTRACT(YEAR FROM submitted_at)::int=", year)
	}
	if month != "" {
		add("EXTRACT(MONTH FROM submitted_at)::int=", month)
	}
	if urgency != "" {
		add("urgency=", urgency)
	}
	if stage != "" {
		add("recruitment_stage=", stage)
	}
	if status != "" {
		add("recruitment_status=", status)
	}
	var total int
	if err := a.DB.QueryRowContext(c, "SELECT count(*) FROM manpower_requests "+where, args...).Scan(&total); err != nil {
		writeError(c, err)
		return
	}
	rows, err := a.DB.QueryContext(c, "SELECT id FROM manpower_requests "+where+" ORDER BY CASE urgency WHEN 'P0' THEN 1 WHEN 'P1' THEN 2 ELSE 3 END,submitted_at NULLS LAST LIMIT $"+strconv.Itoa(len(args)+1)+" OFFSET $"+strconv.Itoa(len(args)+2), append(args, limit, (page-1)*limit)...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []manpowerRequest{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			m, e := scanManpower(c, a, id)
			if e != nil {
				writeError(c, e)
				return
			}
			items = append(items, m)
		}
	}
	var counts struct {
		Open   int `json:"open"`
		Hold   int `json:"hold"`
		Closed int `json:"closed"`
	}
	if err := a.DB.QueryRowContext(c, `SELECT count(*) FILTER(WHERE recruitment_status='Open'),count(*) FILTER(WHERE recruitment_status='Hold'),count(*) FILTER(WHERE recruitment_status='Closed') FROM manpower_requests `+where, args...).Scan(&counts.Open, &counts.Hold, &counts.Closed); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items, "counts": gin.H{"total": total, "open": counts.Open, "hold": counts.Hold, "closed": counts.Closed}, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}})
}
func getManpower(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	m, err := scanManpower(c, a, id)
	if err != nil {
		if err == sql.ErrNoRows {
			fail(c, 404, "Manpower request tidak ditemukan.")
			return
		}
		writeError(c, err)
		return
	}
	if !manpowerAllowed(a, u, m, "manpower.read_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	rows, _ := a.DB.QueryContext(c, `SELECT e.event_type,e.from_value,e.to_value,e.note,e.created_at,u.name FROM manpower_events e JOIN users u ON u.id=e.actor_id WHERE e.request_id=$1 ORDER BY e.created_at ASC`, id)
	history := []gin.H{}
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var typ, from, to, note, actor string
			var at time.Time
			if rows.Scan(&typ, &from, &to, &note, &at, &actor) == nil {
				history = append(history, gin.H{"type": typ, "from": from, "to": to, "note": note, "actor": actor, "createdAt": at})
			}
		}
	}
	ok(c, gin.H{"request": m, "history": history})
}
func listManpowerDrafts(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "manpower.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	rows, err := a.DB.QueryContext(c, `SELECT id FROM manpower_requests WHERE owner_id=$1 AND approval_status='Draft' ORDER BY updated_at DESC`, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []manpowerRequest{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			writeError(c, err)
			return
		}
		m, e := scanManpower(c, a, id)
		if e != nil {
			writeError(c, e)
			return
		}
		items = append(items, m)
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}
func listNotifications(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	rows, err := a.DB.QueryContext(c, `SELECT id,notification_type,title,body,target_path,read_at,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC LIMIT 100`, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, typ, title, body, path string
		var readAt sql.NullTime
		var at time.Time
		if err = rows.Scan(&id, &typ, &title, &body, &path, &readAt, &at); err != nil {
			writeError(c, err)
			return
		}
		var readValue any
		if readAt.Valid {
			readValue = readAt.Time
		}
		items = append(items, gin.H{"id": id, "type": typ, "notificationType": typ, "title": title, "body": body, "targetPath": path, "readAt": readValue, "createdAt": at})
	}
	ok(c, gin.H{"items": items})
}
func createManpower(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "manpower.create") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p manpowerRequest
	if !bind(c, &p) {
		return
	}
	if p.HiringManagerID == nil || strings.TrimSpace(*p.HiringManagerID) == "" {
		fail(c, 400, "Hiring Manager wajib dipilih dari pencarian user.")
		return
	}
	hmName := ""
	if err := a.DB.QueryRowContext(c, `SELECT name FROM users WHERE id=$1 AND status='Active'`, *p.HiringManagerID).Scan(&hmName); err != nil {
		fail(c, 400, "Hiring Manager tidak ditemukan atau tidak aktif.")
		return
	}
	p.HiringManagerName = hmName
	if p.BranchID != nil && *p.BranchID == "" {
		p.BranchID = nil
	}
	if p.ApprovalStatus != "Draft" {
		fail(c, 400, "Request baru harus disimpan sebagai Draft sebelum submit.")
		return
	}
	id := ksuid.New().String()
	number := "MPR-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:6])
	status := "Draft"
	if p.ApprovalStatus == "Submitted" {
		status = "Submitted"
	}
	var submitted any
	if status == "Submitted" {
		submitted = time.Now()
	}
	_, err := a.DB.ExecContext(c, `INSERT INTO manpower_requests(id,request_number,owner_id,hiring_manager_id,google_meet_email,division,position,branch_id,headcount,job_type,urgency,reason,required_qualification,additional_qualification,responsibility,approval_status,recruitment_status,recruitment_stage,submitted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'Open','Sourcing',$17)`, id, number, u.ID, p.HiringManagerID, p.GoogleMeetEmail, p.Division, p.Position, p.BranchID, p.Headcount, p.JobType, p.Urgency, p.Reason, p.RequiredQualification, p.AdditionalQualification, p.Responsibility, status, submitted)
	if err != nil {
		writeError(c, err)
		return
	}
	m, _ := scanManpower(c, a, id)
	ok(c, m)
}
func updateManpower(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	m, err := scanManpower(c, a, id)
	if err != nil {
		fail(c, 404, "Manpower request tidak ditemukan.")
		return
	}
	if m.OwnerID != u.ID || !(m.ApprovalStatus == "Draft" || m.ApprovalStatus == "Need Revision") {
		fail(c, 403, "Request tidak dapat diedit.")
		return
	}
	var p manpowerRequest
	if !bind(c, &p) {
		return
	}
	if p.HiringManagerID == nil || strings.TrimSpace(*p.HiringManagerID) == "" {
		fail(c, 400, "Hiring Manager wajib dipilih dari pencarian user.")
		return
	}
	hmName := ""
	if err = a.DB.QueryRowContext(c, `SELECT name FROM users WHERE id=$1 AND status='Active'`, *p.HiringManagerID).Scan(&hmName); err != nil {
		fail(c, 400, "Hiring Manager tidak ditemukan atau tidak aktif.")
		return
	}
	p.HiringManagerName = hmName
	if p.BranchID != nil && *p.BranchID == "" {
		p.BranchID = nil
	}
	if m.ApprovalStatus == "Need Revision" {
		if err = validateManpower(c, a, p); err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	_, err = a.DB.ExecContext(c, `UPDATE manpower_requests SET hiring_manager_id=$2,google_meet_email=$3,division=$4,position=$5,branch_id=$6,headcount=$7,job_type=$8,urgency=$9,reason=$10,required_qualification=$11,additional_qualification=$12,responsibility=$13,version=version+1,updated_at=now() WHERE id=$1`, id, p.HiringManagerID, p.GoogleMeetEmail, p.Division, p.Position, p.BranchID, p.Headcount, p.JobType, p.Urgency, p.Reason, p.RequiredQualification, p.AdditionalQualification, p.Responsibility)
	if err != nil {
		writeError(c, err)
		return
	}
	m, _ = scanManpower(c, a, id)
	ok(c, m)
}
func submitManpower(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	m, err := scanManpower(c, a, id)
	if err != nil {
		fail(c, 404, "Manpower request tidak ditemukan.")
		return
	}
	if m.OwnerID != u.ID || !(m.ApprovalStatus == "Draft" || m.ApprovalStatus == "Need Revision" || m.ApprovalStatus == "Submitted") {
		fail(c, 409, "Request tidak dapat disubmit pada status ini.")
		return
	}
	if m.ApprovalStatus == "Submitted" {
		ok(c, m)
		return
	}
	if err := validateManpower(c, a, m); err != nil {
		fail(c, 400, err.Error())
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(c, `UPDATE manpower_requests SET approval_status='Submitted',submitted_at=COALESCE(submitted_at,now()),version=version+1,updated_at=now() WHERE id=$1 AND version=$2 AND approval_status IN ('Draft','Need Revision')`, id, m.Version)
	if err != nil {
		writeError(c, err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		fail(c, 409, "Request sudah berubah atau dikirim; muat ulang halaman.")
		return
	}
	rows, err := tx.QueryContext(c, `SELECT DISTINCT u.id FROM users u JOIN user_roles ur ON ur.user_id=u.id JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id WHERE u.status='Active' AND p.permission_key='manpower.review'`)
	if err != nil {
		writeError(c, err)
		return
	}
	reviewerIDs := []string{}
	for rows.Next() {
		var reviewerID string
		if err = rows.Scan(&reviewerID); err != nil {
			writeError(c, err)
			return
		}
		reviewerIDs = append(reviewerIDs, reviewerID)
	}
	if err = rows.Err(); err != nil {
		writeError(c, err)
		return
	}
	rows.Close()
	for _, reviewerID := range reviewerIDs {
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'manpower_review','Manpower request perlu direview',$3,$4) ON CONFLICT DO NOTHING`, ksuid.New().String(), reviewerID, m.RequestNumber+" · "+m.Position, "/manpower/"+m.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	m, _ = scanManpower(c, a, id)
	ok(c, m)
}
func manpowerApproval(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "manpower.review") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if !bind(c, &p) {
		return
	}
	m, err := scanManpower(c, a, id)
	if err != nil {
		fail(c, 404, "Manpower request tidak ditemukan.")
		return
	}
	if (p.Action == "reject" || p.Action == "request_revision") && strings.TrimSpace(p.Note) == "" {
		fail(c, 400, "Catatan wajib diisi.")
		return
	}
	to := ""
	switch p.Action {
	case "start_review":
		if m.ApprovalStatus != "Submitted" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "Under Review"
	case "approve":
		if m.ApprovalStatus != "Under Review" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "Approved"
	case "reject":
		if m.ApprovalStatus != "Under Review" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "Rejected"
	case "request_revision":
		if m.ApprovalStatus != "Under Review" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "Need Revision"
	default:
		fail(c, 400, "Action tidak valid.")
		return
	}
	tx, _ := a.DB.BeginTx(c, nil)
	defer tx.Rollback()
	res, err := tx.ExecContext(c, `UPDATE manpower_requests SET approval_status=$2,version=version+1,updated_at=now() WHERE id=$1 AND version=$3`, id, to, m.Version)
	if err != nil {
		writeError(c, err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		fail(c, 409, "Request berubah; muat ulang sebelum mencoba lagi.")
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO manpower_events(id,request_id,actor_id,event_type,from_value,to_value,note) VALUES($1,$2,$3,'approval',$4,$5,$6)`, ksuid.New().String(), id, u.ID, m.ApprovalStatus, to, p.Note); err != nil {
		writeError(c, err)
		return
	}
	if p.Action == "request_revision" {
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'manpower_revision','Manpower request perlu direvisi',$3,$4)`, ksuid.New().String(), m.OwnerID, m.RequestNumber+" · "+p.Note, "/manpower/"+m.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	if p.Action == "request_revision" {
		broadcastNotification()
	}
	m, _ = scanManpower(c, a, id)
	ok(c, m)
}
func manpowerRecruitment(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	m, err := scanManpower(c, a, id)
	if err != nil {
		fail(c, 404, "Manpower request tidak ditemukan.")
		return
	}
	perm := map[string]string{"next_stage": "manpower.progress", "hold": "manpower.hold", "continue": "manpower.hold", "close": "manpower.close"}[p.Action]
	if perm == "" || !a.Can(u, perm) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	toStatus, toStage := m.RecruitmentStatus, m.RecruitmentStage
	event := p.Action
	if m.ApprovalStatus != "Approved" {
		fail(c, 409, "Recruitment hanya dapat diproses setelah approval.")
		return
	}
	switch p.Action {
	case "next_stage":
		if m.RecruitmentStatus != "Open" {
			fail(c, 409, "Position tidak sedang Open.")
			return
		}
		stages := []string{"Sourcing", "HR Interview", "User Interview", "Offering", "Hired"}
		i := 0
		for i < len(stages) && stages[i] != m.RecruitmentStage {
			i++
		}
		if i >= len(stages)-1 {
			fail(c, 409, "Recruitment sudah berada di tahap terakhir.")
			return
		}
		toStage = stages[i+1]
	case "hold":
		if m.RecruitmentStatus != "Open" {
			fail(c, 409, "Position tidak sedang Open.")
			return
		}
		toStatus = "Hold"
	case "continue":
		if m.RecruitmentStatus != "Hold" {
			fail(c, 409, "Position tidak sedang Hold.")
			return
		}
		toStatus = "Open"
	case "close":
		if m.RecruitmentStatus == "Closed" || strings.TrimSpace(p.Reason) == "" {
			fail(c, 400, "Alasan close wajib diisi dan position belum boleh Closed.")
			return
		}
		toStatus = "Closed"
	default:
		fail(c, 400, "Action tidak valid.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(c, `UPDATE manpower_requests SET recruitment_status=$2,recruitment_stage=$3,close_reason=CASE WHEN $2='Closed' THEN $4 ELSE close_reason END,version=version+1,updated_at=now() WHERE id=$1 AND version=$5`, id, toStatus, toStage, p.Reason, m.Version)
	if err != nil {
		writeError(c, err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		fail(c, 409, "Request berubah; muat ulang sebelum mencoba lagi.")
		return
	}
	from, to := m.RecruitmentStage, toStage
	if toStatus != m.RecruitmentStatus {
		from = m.RecruitmentStatus
		to = toStatus
	}
	if _, err = tx.ExecContext(c, `INSERT INTO manpower_events(id,request_id,actor_id,event_type,from_value,to_value,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, event, from, to, p.Reason); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	m, _ = scanManpower(c, a, id)
	ok(c, m)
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

func createRole(c *gin.Context, a *auth.Service) {
	var p struct {
		Name        string `json:"name"`
		Key         string `json:"key"`
		Description string `json:"description"`
	}
	if !bind(c, &p) {
		return
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Key = strings.ToLower(strings.TrimSpace(p.Key))
	if p.Name == "" || p.Key == "" || strings.ContainsAny(p.Key, " \t\r\n") || p.Key == "superadmin" {
		fail(c, 400, "Nama dan key role valid wajib diisi.")
		return
	}
	id := ksuid.New().String()
	_, err := a.DB.ExecContext(c, `INSERT INTO roles(id,role_key,name,description,is_system_default,is_assignable) VALUES($1,$2,$3,$4,false,true)`, id, p.Key, p.Name, p.Description)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			fail(c, 409, "Role name atau key sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'role.created','role',$3,$4)`, ksuid.New().String(), actor.ID, id, p.Name)
	listRoles(c, a)
}

func updateRole(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if !bind(c, &p) {
		return
	}
	var system, assignable bool
	if err := a.DB.QueryRowContext(c, `SELECT is_system_default,is_assignable FROM roles WHERE id=$1`, id).Scan(&system, &assignable); err != nil {
		fail(c, 404, "Role tidak ditemukan.")
		return
	}
	if system {
		fail(c, 409, "System Default role tidak dapat diubah.")
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE roles SET name=COALESCE($2,name),description=COALESCE($3,description) WHERE id=$1`, id, p.Name, p.Description)
	if err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'role.updated','role',$3,'role metadata updated')`, ksuid.New().String(), actor.ID, id)
	listRoles(c, a)
}

func listPermissions(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT id,permission_key,description FROM permissions ORDER BY permission_key`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, key, desc string
		if rows.Scan(&id, &key, &desc) == nil {
			items = append(items, gin.H{"id": id, "key": key, "description": desc})
		}
	}
	ok(c, items)
}

func listDivisions(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT id,code,name,status FROM divisions ORDER BY name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, status string
		if rows.Scan(&id, &code, &name, &status) == nil {
			items = append(items, gin.H{"id": id, "code": code, "name": name, "status": status})
		}
	}
	ok(c, items)
}
func createDivision(c *gin.Context, a *auth.Service) {
	var p struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	if strings.TrimSpace(p.Code) == "" || strings.TrimSpace(p.Name) == "" {
		fail(c, 400, "Code dan nama division wajib diisi.")
		return
	}
	status := strings.TrimSpace(p.Status)
	if status == "" {
		status = "Active"
	}
	_, err := a.DB.ExecContext(c, `INSERT INTO divisions(id,code,name,status) VALUES($1,$2,$3,$4)`, ksuid.New().String(), strings.ToUpper(strings.TrimSpace(p.Code)), strings.TrimSpace(p.Name), status)
	if err != nil {
		fail(c, 409, "Code atau nama division sudah digunakan.")
		return
	}
	listDivisions(c, a)
}
func updateDivision(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE divisions SET name=COALESCE($2,name),status=COALESCE($3,status),updated_at=now() WHERE id=$1`, id, p.Name, p.Status)
	if err != nil {
		writeError(c, err)
		return
	}
	listDivisions(c, a)
}
func listBranches(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `SELECT id,code,name,status FROM branches ORDER BY name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, status string
		if rows.Scan(&id, &code, &name, &status) == nil {
			items = append(items, gin.H{"id": id, "code": code, "name": name, "status": status})
		}
	}
	ok(c, items)
}
func createBranch(c *gin.Context, a *auth.Service) {
	var p struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	if strings.TrimSpace(p.Code) == "" || strings.TrimSpace(p.Name) == "" {
		fail(c, 400, "Code dan nama branch wajib diisi.")
		return
	}
	status := strings.TrimSpace(p.Status)
	if status == "" {
		status = "Active"
	}
	_, err := a.DB.ExecContext(c, `INSERT INTO branches(id,code,name,status) VALUES($1,$2,$3,$4)`, ksuid.New().String(), strings.ToUpper(strings.TrimSpace(p.Code)), strings.TrimSpace(p.Name), status)
	if err != nil {
		fail(c, 409, "Code branch sudah digunakan.")
		return
	}
	listBranches(c, a)
}
func updateBranch(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
	}
	if !bind(c, &p) {
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE branches SET name=COALESCE($2,name),status=COALESCE($3,status),updated_at=now() WHERE id=$1`, id, p.Name, p.Status)
	if err != nil {
		writeError(c, err)
		return
	}
	listBranches(c, a)
}

func setRolePermissions(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		PermissionKeys []string `json:"permissionKeys"`
	}
	if !bind(c, &p) {
		return
	}
	var system bool
	if err := a.DB.QueryRowContext(c, `SELECT is_system_default FROM roles WHERE id=$1`, id).Scan(&system); err != nil {
		fail(c, 404, "Role tidak ditemukan.")
		return
	}
	if system {
		fail(c, 409, "Permission System Default role tidak dapat diubah.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(c, `DELETE FROM role_permissions WHERE role_id=$1`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	for _, key := range p.PermissionKeys {
		var n int
		if err = tx.QueryRowContext(c, `SELECT count(*) FROM permissions WHERE permission_key=$1`, key).Scan(&n); err != nil || n != 1 {
			fail(c, 400, "Permission tidak valid.")
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO role_permissions(role_id,permission_id) SELECT $1,id FROM permissions WHERE permission_key=$2`, id, key); err != nil {
			writeError(c, err)
			return
		}
	}
	actor, _ := current(c)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,'role.permissions_changed','role',$3,'permissions replaced')`, ksuid.New().String(), actor.ID, id)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"roleId": id, "permissionKeys": p.PermissionKeys})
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

type wegrowActivity struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	Category             string  `json:"category"`
	Unit                 string  `json:"unit"`
	Description          string  `json:"description"`
	EvidenceRequirements string  `json:"evidenceRequirements"`
	Mode                 string  `json:"mode"`
	Active               bool    `json:"active"`
	Rate                 float64 `json:"seedsRate"`
}

func wegrowActivities(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	activityWhere := "a.active"
	if a.Can(u, "wegrow.configure") {
		activityWhere = "TRUE"
	}
	rows, err := a.DB.QueryContext(c, `SELECT a.id,a.name,a.category,a.unit,a.description,a.evidence_requirements,a.mode,a.active,COALESCE((SELECT rv.seeds_rate FROM wegrow_rule_versions rv WHERE rv.activity_id=a.id ORDER BY rv.version DESC LIMIT 1),0) FROM wegrow_activities a WHERE `+activityWhere+` ORDER BY a.name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []wegrowActivity{}
	for rows.Next() {
		var x wegrowActivity
		if rows.Scan(&x.ID, &x.Name, &x.Category, &x.Unit, &x.Description, &x.EvidenceRequirements, &x.Mode, &x.Active, &x.Rate) == nil {
			items = append(items, x)
		}
	}
	ok(c, items)
}
func wegrowCreateActivity(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Name, Category, Unit, Description, EvidenceRequirements, Mode string
		SeedsRate                                                     float64 `json:"seedsRate"`
	}
	if !bind(c, &p) {
		return
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Category = strings.TrimSpace(p.Category)
	p.Unit = strings.TrimSpace(p.Unit)
	p.Description = strings.TrimSpace(p.Description)
	p.EvidenceRequirements = strings.TrimSpace(p.EvidenceRequirements)
	p.Mode = strings.TrimSpace(p.Mode)
	if p.Name == "" || p.Unit == "" || p.Description == "" || p.EvidenceRequirements == "" || p.SeedsRate < 0 || !map[string]bool{"Do More": true, "Be More": true, "Get More": true}[p.Category] || !map[string]bool{"Manual": true, "Automatic": true}[p.Mode] {
		fail(c, 400, "Activity, kategori, satuan, deskripsi, mode, dan Seeds rate wajib valid.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	id := ksuid.New().String()
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.Name, p.Category, p.Unit, p.Description, p.EvidenceRequirements, p.Mode, u.ID); err != nil {
		fail(c, 409, "Nama activity sudah digunakan.")
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,$3,$4)`, ksuid.New().String(), id, p.SeedsRate, u.ID); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	wegrowActivities(c, a)
}
func wegrowUpdateActivity(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Description          *string  `json:"description"`
		EvidenceRequirements *string  `json:"evidenceRequirements"`
		Active               *bool    `json:"active"`
		SeedsRate            *float64 `json:"seedsRate"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		if v == "" {
			fail(c, 400, "Description wajib diisi.")
			return
		}
		p.Description = &v
	}
	if p.EvidenceRequirements != nil {
		v := strings.TrimSpace(*p.EvidenceRequirements)
		if v == "" {
			fail(c, 400, "Evidence requirements wajib diisi.")
			return
		}
		p.EvidenceRequirements = &v
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(c, `UPDATE wegrow_activities SET description=COALESCE($2,description),evidence_requirements=COALESCE($3,evidence_requirements),active=COALESCE($4,active),updated_at=now() WHERE id=$1`, id, p.Description, p.EvidenceRequirements, p.Active); err != nil {
		writeError(c, err)
		return
	}
	if p.SeedsRate != nil {
		var v int
		if err = tx.QueryRowContext(c, `SELECT COALESCE(MAX(version),0)+1 FROM wegrow_rule_versions WHERE activity_id=$1`, id).Scan(&v); err != nil {
			writeError(c, err)
			return
		}
		if *p.SeedsRate < 0 {
			fail(c, 400, "Seeds rate tidak boleh negatif.")
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,$3,$4,$5)`, ksuid.New().String(), id, v, *p.SeedsRate, u.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	wegrowActivities(c, a)
}
func wegrowCutoffDay(c context.Context, db *sql.DB, t time.Time) (int, error) {
	var configured int
	err := db.QueryRowContext(c, `SELECT cutoff_day FROM wegrow_settings WHERE setting_key='monthly'`).Scan(&configured)
	if err == sql.ErrNoRows {
		configured = 31
		err = nil
	}
	if err != nil {
		return 0, err
	}
	loc := time.FixedZone("WIB", 7*60*60)
	local := t.In(loc)
	lastDay := time.Date(local.Year(), local.Month()+1, 0, 0, 0, 0, 0, loc).Day()
	if configured > lastDay {
		configured = lastDay
	}
	return configured, nil
}
func wegrowCutoff(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") && !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	day, err := wegrowCutoffDay(c, a.DB, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"cutoffDay": day, "defaultDay": 31, "timezone": "Asia/Jakarta"})
}
func wegrowUpdateCutoff(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		CutoffDay int `json:"cutoffDay"`
	}
	if !bind(c, &p) {
		return
	}
	if p.CutoffDay < 1 || p.CutoffDay > 31 {
		fail(c, 400, "Cutoff harus antara tanggal 1 sampai 31.")
		return
	}
	_, err := a.DB.ExecContext(c, `INSERT INTO wegrow_settings(setting_key,cutoff_day,updated_by) VALUES('monthly',$1,$2) ON CONFLICT(setting_key) DO UPDATE SET cutoff_day=EXCLUDED.cutoff_day,updated_by=EXCLUDED.updated_by,updated_at=now()`, p.CutoffDay, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"cutoffDay": p.CutoffDay, "timezone": "Asia/Jakarta"})
}
func wegrowPeriod(t time.Time) string { return t.In(time.FixedZone("WIB", 7*60*60)).Format("2006-01") }
func wegrowSubmissions(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	review := a.Can(u, "wegrow.read_verification_queue") && c.Query("scope") != "own"
	where := "owner_id=$1"
	args := []any{u.ID}
	if review {
		where = "TRUE"
		args = nil
	}
	rows, err := a.DB.QueryContext(c, `SELECT s.id,u.name,a.name,a.unit,s.quantity,s.rate_snapshot,s.potential_seeds,s.period_key,s.status,s.evidence,s.activity_details,s.note,s.submitted_at,s.updated_at FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id JOIN users u ON u.id=s.owner_id WHERE `+where+` ORDER BY s.submitted_at DESC`, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, ownerName, name, unit, period, status string
		var q, rate, potential float64
		var evidence []byte
		var details, note string
		var submitted, updated time.Time
		if rows.Scan(&id, &ownerName, &name, &unit, &q, &rate, &potential, &period, &status, &evidence, &details, &note, &submitted, &updated) == nil {
			var evidenceValue any
			_ = json.Unmarshal(evidence, &evidenceValue)
			items = append(items, gin.H{"id": id, "ownerName": ownerName, "activity": name, "unit": unit, "quantity": q, "rateSnapshot": rate, "potentialSeeds": potential, "period": period, "status": status, "evidence": evidenceValue, "activityDetails": details, "note": note, "submittedAt": submitted, "updatedAt": updated})
		}
	}
	ok(c, gin.H{"items": items, "reviewer": review})
}
func wegrowCreateSubmission(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		ActivityID      string           `json:"activityId"`
		Quantity        float64          `json:"quantity"`
		ActivityDetails string           `json:"activityDetails"`
		Evidence        []map[string]any `json:"evidence"`
		IdempotencyKey  string           `json:"idempotencyKey"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Quantity <= 0 || p.Quantity != math.Trunc(p.Quantity) || strings.TrimSpace(p.ActivityDetails) == "" || len(p.Evidence) == 0 || len(p.Evidence) > 5 || strings.TrimSpace(p.IdempotencyKey) == "" {
		fail(c, 400, "Activity, quantity bulat positif, detail aktivitas, evidence, dan idempotencyKey wajib valid.")
		return
	}
	var activity, mode string
	var rate float64
	err := a.DB.QueryRowContext(c, `SELECT a.name,a.mode,rv.seeds_rate FROM wegrow_activities a JOIN LATERAL (SELECT seeds_rate FROM wegrow_rule_versions WHERE activity_id=a.id ORDER BY version DESC LIMIT 1) rv ON true WHERE a.id=$1 AND a.active`, p.ActivityID).Scan(&activity, &mode, &rate)
	if err != nil {
		fail(c, 400, "Activity tidak ditemukan atau tidak aktif.")
		return
	}
	if mode == "Automatic" {
		fail(c, 400, "Activity automatic belum menerima klaim manual sebelum integrasi tersedia.")
		return
	}
	now := time.Now()
	cutoff, err := wegrowCutoffDay(c, a.DB, now)
	if err != nil {
		writeError(c, err)
		return
	}
	localNow := now.In(time.FixedZone("WIB", 7*60*60))
	if localNow.Day() > cutoff {
		fail(c, 422, fmt.Sprintf("Submission ditolak. Cutoff bulan ini adalah tanggal %d (Asia/Jakarta). Pengajuan berikutnya dapat dilakukan pada bulan depan.", cutoff))
		return
	}
	id := ksuid.New().String()
	potential := p.Quantity * rate
	evidence, _ := json.Marshal(p.Evidence)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var existing string
	if err = tx.QueryRowContext(c, `SELECT id FROM wegrow_submissions WHERE owner_id=$1 AND idempotency_key=$2`, u.ID, p.IdempotencyKey).Scan(&existing); err == nil {
		wegrowSubmission(c, a, existing)
		return
	}
	var ruleID string
	if err = tx.QueryRowContext(c, `SELECT id FROM wegrow_rule_versions WHERE activity_id=$1 ORDER BY version DESC LIMIT 1`, p.ActivityID).Scan(&ruleID); err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO wegrow_submissions(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,evidence,activity_details,idempotency_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'Pending',$9,$10,$11)`, id, p.ActivityID, ruleID, u.ID, p.Quantity, rate, potential, wegrowPeriod(now), evidence, strings.TrimSpace(p.ActivityDetails), p.IdempotencyKey)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,to_status) VALUES($1,$2,$3,'submitted','Pending')`, ksuid.New().String(), id, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	wegrowSubmission(c, a, id)
}

func wegrowUploadEvidence(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if a.Storage == nil {
		fail(c, 503, "Object storage belum dikonfigurasi.")
		return
	}
	const maxSize = 10 << 20
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		fail(c, 400, "File evidence wajib dipilih.")
		return
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxSize {
		fail(c, 413, "Ukuran setiap evidence maksimal 10 MB.")
		return
	}
	name := filepath.Base(header.Filename)
	if name == "." || name == "" {
		fail(c, 400, "Nama file evidence tidak valid.")
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	key, err := a.Storage.Put(c, ksuid.New().String()+"-"+name, contentType, header.Size, file)
	if err != nil {
		log.Printf("wegrow evidence upload failed: %v", err)
		fail(c, 502, "Evidence gagal di-upload ke MinIO. Periksa endpoint, bucket, access key, dan secret key MinIO.")
		return
	}
	url, err := a.Storage.URL(c, key)
	if err != nil {
		log.Printf("wegrow evidence url failed: %v", err)
		fail(c, 502, "Evidence berhasil disimpan, tetapi link preview gagal dibuat oleh MinIO. Periksa konfigurasi MinIO.")
		return
	}
	ok(c, gin.H{"name": name, "size": header.Size, "type": contentType, "objectKey": key, "url": url})
}
func wegrowSubmission(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var owner string
	var activity, unit, desc, details, status, note, period string
	var q, rate, potential float64
	var evidence []byte
	var submitted, updated time.Time
	err := a.DB.QueryRowContext(c, `SELECT s.owner_id,a.name,a.unit,a.description,s.activity_details,s.quantity,s.rate_snapshot,s.potential_seeds,s.status,s.evidence,s.note,s.period_key,s.submitted_at,s.updated_at FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id WHERE s.id=$1`, id).Scan(&owner, &activity, &unit, &desc, &details, &q, &rate, &potential, &status, &evidence, &note, &period, &submitted, &updated)
	if err == sql.ErrNoRows {
		fail(c, 404, "Submission tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID && !a.Can(u, "wegrow.read_verification_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var ev any
	_ = json.Unmarshal(evidence, &ev)
	ok(c, gin.H{"id": id, "activity": activity, "unit": unit, "description": desc, "activityDetails": details, "quantity": q, "rateSnapshot": rate, "potentialSeeds": potential, "status": status, "evidence": ev, "note": note, "period": period, "submittedAt": submitted, "updatedAt": updated})
}
func wegrowDecision(c *gin.Context, a *auth.Service, id, next string) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.verify") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var note string
	if c.Request.ContentLength > 0 {
		var p struct {
			Note string `json:"note"`
		}
		if !bind(c, &p) {
			return
		}
		note = strings.TrimSpace(p.Note)
	}
	if (next == "Rejected" || next == "Need Revision") && note == "" {
		fail(c, 400, "Catatan wajib diisi untuk Reject atau Request Revision.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var owner string
	var potential float64
	var status string
	if err = tx.QueryRowContext(c, `SELECT owner_id,potential_seeds,status FROM wegrow_submissions WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &potential, &status); err == sql.ErrNoRows {
		fail(c, 404, "Submission tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if status != "Pending" && status != "Need Revision" {
		fail(c, 409, "Submission sudah diproses.")
		return
	}
	if next == "Approved" {
	}
	if _, err = tx.ExecContext(c, `UPDATE wegrow_submissions SET status=$2,note=$3,version=version+1,updated_at=now() WHERE id=$1`, id, next, note); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, strings.ToLower(strings.ReplaceAll(next, " ", "_")), status, next, note); err != nil {
		writeError(c, err)
		return
	}
	if next == "Approved" {
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_by) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, id, owner, potential, potential, u.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,target_type,target_id,summary) VALUES($1,$2,$3,'wegrow_submission',$4,$5)`, ksuid.New().String(), u.ID, "wegrow."+strings.ToLower(strings.ReplaceAll(next, " ", "_")), id, note)
	if next == "Rejected" || next == "Need Revision" || next == "Approved" {
		title := "WeGrow submission diperbarui"
		if next == "Rejected" {
			title = "WeGrow submission ditolak"
		} else if next == "Need Revision" {
			title = "WeGrow submission perlu direvisi"
		} else {
			title = "WeGrow submission disetujui"
		}
		_, _ = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,$3,$4,$5,$6)`, ksuid.New().String(), owner, "wegrow_"+strings.ToLower(strings.ReplaceAll(next, " ", "_")), title, note, "/wegrow")
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	wegrowSubmission(c, a, id)
}
func wegrowLeaderboard(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	period := c.DefaultQuery("period", "all")
	tz := time.FixedZone("WIB", 7*60*60)
	now := time.Now().In(tz)
	start := time.Time{}
	switch period {
	case "monthly":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, tz)
	case "quarterly":
		start = time.Date(now.Year(), ((now.Month()-1)/3)*3+1, 1, 0, 0, 0, 0, tz)
	case "half-yearly":
		m := time.Month(1)
		if now.Month() > 6 {
			m = 7
		}
		start = time.Date(now.Year(), m, 1, 0, 0, 0, 0, tz)
	case "annually":
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, tz)
	}
	args := []any{}
	filter := ""
	if !start.IsZero() {
		filter = " AND c.credited_at >= $1"
		args = append(args, start)
	}
	rows, err := a.DB.QueryContext(c, `SELECT c.owner_id,u.name,SUM(c.approved_seeds) FROM wegrow_seed_credits c JOIN users u ON u.id=c.owner_id WHERE TRUE`+filter+` GROUP BY c.owner_id,u.name ORDER BY SUM(c.approved_seeds) DESC,MIN(c.credited_at) ASC,u.name ASC LIMIT 5`, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	rank := 1
	myRank := 0
	for rows.Next() {
		var id, name string
		var seeds float64
		if rows.Scan(&id, &name, &seeds) == nil {
			items = append(items, gin.H{"rank": rank, "userId": id, "name": name, "approvedSeeds": seeds})
			if id == u.ID {
				myRank = rank
			}
			rank++
		}
	}
	if myRank == 0 {
		var n int
		q := `SELECT count(*)+1 FROM (SELECT c.owner_id FROM wegrow_seed_credits c WHERE TRUE` + filter + ` GROUP BY c.owner_id) x`
		if len(args) > 0 {
			_ = a.DB.QueryRowContext(c, q, args...).Scan(&n)
		} else {
			_ = a.DB.QueryRowContext(c, q).Scan(&n)
		}
		myRank = n
	}
	ok(c, gin.H{"period": period, "timezone": "Asia/Jakarta", "items": items, "myRank": myRank})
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
