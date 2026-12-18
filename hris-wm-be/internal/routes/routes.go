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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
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
	c.Header("X-Accel-Buffering", "no")
	fmt.Fprint(c.Writer, ": connected\n\n")
	c.Writer.Flush()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	c.Stream(func(w io.Writer) bool {
		select {
		case <-heartbeat.C:
			_, err := fmt.Fprint(w, ": keepalive\n\n")
			return err == nil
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
	secured.POST("/auth/change-password", func(c *gin.Context) {
		u, _ := current(c)
		var p struct {
			NewPassword string `json:"newPassword"`
		}
		if !bind(c, &p) {
			return
		}
		if err := a.CompleteFirstLogin(c, u.ID, p.NewPassword); err != nil {
			writeError(c, err)
			return
		}
		ok(c, gin.H{"changed": true})
	})
	secured.GET("/me", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "profile.read_self") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		ok(c, u)
	})
	secured.GET("/me/profile", func(c *gin.Context) { directorySelfProfile(c, a) })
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
		summary, err := queryWegrowUserSummary(c, a.DB, u.ID, wegrowNow(a))
		if err != nil {
			writeError(c, err)
			return
		}
		ok(c, gin.H{
			"services": services,
			"weGrow": gin.H{
				"available":           true,
				"activeSeeds":         summary.ActiveSeeds,
				"totalSeeds":          summary.TotalSeeds,
				"approvedSeeds":       summary.TotalSeeds,
				"pendingSubmissions":  summary.PendingSubmissions,
				"revisionSubmissions": summary.RevisionSubmissions,
				"pendingSeeds":        summary.PendingSeeds,
				"period":              summary.Period,
				"message":             "WeGrow aktif. Buka halaman WeGrow untuk aktivitas, Seeds, dan leaderboard.",
			},
		})
	})
	secured.GET("/my-requests", func(c *gin.Context) {
		u, _ := current(c)
		if !a.Can(u, "requests.read_own") {
			fail(c, 403, "Akses tidak diizinkan.")
			return
		}
		rows, err := a.DB.QueryContext(c, `SELECT id,request_number,title,status,submitted_at FROM idp_requests WHERE owner_id=$1 AND status<>'Draft' ORDER BY submitted_at DESC`, u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		defer rows.Close()
		items := []gin.H{}
		for rows.Next() {
			var id, number, title, status string
			var submitted *time.Time
			if err = rows.Scan(&id, &number, &title, &status, &submitted); err != nil {
				writeError(c, err)
				return
			}
			items = append(items, gin.H{"id": id, "requestNumber": number, "service": "Individual Development Plan", "title": title, "status": status, "submittedAt": submitted, "href": "/services/idp/" + id})
		}
		if err = rows.Err(); err != nil {
			writeError(c, err)
			return
		}
		caseRows, caseErr := a.DB.QueryContext(c, `SELECT id,kind,request_number,title,status,submitted_at FROM people_cases WHERE owner_id=$1 AND kind IN ('loan','legal') ORDER BY submitted_at DESC`, u.ID)
		if caseErr != nil {
			writeError(c, caseErr)
			return
		}
		defer caseRows.Close()
		for caseRows.Next() {
			var id, kind, number, title, status string
			var submitted time.Time
			if caseErr = caseRows.Scan(&id, &kind, &number, &title, &status, &submitted); caseErr != nil {
				writeError(c, caseErr)
				return
			}
			label := "Employee Loan"
			if kind == "legal" {
				label = "Legal Request"
			}
			items = append(items, gin.H{"id": id, "requestNumber": number, "service": label, "title": title, "status": status, "submittedAt": submitted, "href": "/services/" + kind + "/" + id})
		}
		if caseErr = caseRows.Err(); caseErr != nil {
			writeError(c, caseErr)
			return
		}
		ok(c, gin.H{"items": items, "pagination": gin.H{"page": 1, "limit": len(items), "totalItems": len(items), "totalPages": 1}, "filters": gin.H{"status": "", "q": ""}})
	})
	secured.GET("/branches", func(c *gin.Context) {
		rows, err := a.DB.QueryContext(c, `SELECT id,code,name,status,schedule_type FROM branches WHERE status='Active' ORDER BY name`)
		if err != nil {
			writeError(c, err)
			return
		}
		defer rows.Close()
		items := []gin.H{}
		for rows.Next() {
			var id, code, name, status, scheduleType string
			if rows.Scan(&id, &code, &name, &status, &scheduleType) == nil {
				items = append(items, gin.H{"id": id, "code": code, "name": name, "status": status, "scheduleType": scheduleType})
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
	secured.GET("/admin/branches", requirePermission(a, "branch.read"), func(c *gin.Context) { listBranches(c, a) })
	admin := secured.Group("/admin")
	admin.Use(requirePermission(a, "user.manage"))
	admin.GET("/users", func(c *gin.Context) { listUsers(c, a) })
	admin.GET("/users/eligible-employees", func(c *gin.Context) { eligibleUserEmployees(c, a) })
	admin.POST("/users", func(c *gin.Context) { createUserFromDirectory(c, a) })
	admin.POST("/users/:id/resend-activation", func(c *gin.Context) { resendUserActivation(c, a) })
	admin.GET("/users/:id", func(c *gin.Context) { getUser(c, a, c.Param("id")) })
	admin.PATCH("/users/:id", func(c *gin.Context) { updateUser(c, a, c.Param("id")) })
	admin.POST("/users/:id/activate", func(c *gin.Context) { setUserStatus(c, a, c.Param("id"), "Active") })
	admin.POST("/users/:id/deactivate", func(c *gin.Context) { setUserStatus(c, a, c.Param("id"), "Inactive") })
	admin.PUT("/users/:id/roles", func(c *gin.Context) { setUserRoles(c, a, c.Param("id")) })
	roles := secured.Group("/admin")
	roles.Use(requirePermission(a, "role.read"))
	roles.GET("/roles", func(c *gin.Context) { listRoles(c, a) })
	roles.GET("/roles/:id/permissions", func(c *gin.Context) { getRolePermissions(c, a, c.Param("id")) })
	roles.GET("/permissions", func(c *gin.Context) { listPermissions(c, a) })
	roles.POST("/roles", requirePermission(a, "role.manage"), func(c *gin.Context) { createRole(c, a) })
	roles.PATCH("/roles/:id", requirePermission(a, "role.manage"), func(c *gin.Context) { updateRole(c, a, c.Param("id")) })
	roles.DELETE("/roles/:id", requirePermission(a, "role.manage"), func(c *gin.Context) { deleteRole(c, a, c.Param("id")) })
	roles.POST("/roles/:id/assign", requirePermission(a, "role.manage"), func(c *gin.Context) { assignRoleToUsers(c, a, c.Param("id")) })
	roles.PUT("/roles/:id/permissions", requirePermission(a, "permission.configure"), func(c *gin.Context) { setRolePermissions(c, a, c.Param("id")) })
	audit := secured.Group("/admin/audit-events")
	audit.Use(requirePermission(a, "audit.read"))
	audit.GET("", func(c *gin.Context) { listAudit(c, a) })
	audit.GET("/:id", func(c *gin.Context) { getAudit(c, a, c.Param("id")) })
	admin.POST("/divisions", func(c *gin.Context) { createDivision(c, a) })
	admin.PATCH("/divisions/:id", func(c *gin.Context) { updateDivision(c, a, c.Param("id")) })
	branchAdmin := secured.Group("/admin")
	branchAdmin.Use(requirePermission(a, "branch.manage"))
	branchAdmin.POST("/branches", func(c *gin.Context) { createBranch(c, a) })
	branchAdmin.PATCH("/branches/:id", func(c *gin.Context) { updateBranch(c, a, c.Param("id")) })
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
	registerIDPRoutes(secured, a)
	registerPeopleCaseRoutes(secured, a)
	registerAttendanceRoutes(secured, a)
	registerEmployeeDirectoryRoutes(secured, a)
	secured.GET("/wegrow/summary", func(c *gin.Context) { wegrowSummary(c, a) })
	secured.GET("/wegrow/period", func(c *gin.Context) { wegrowGetPeriod(c, a) })
	secured.PUT("/wegrow/period", func(c *gin.Context) { wegrowUpdatePeriod(c, a) })
	secured.PATCH("/wegrow/period", func(c *gin.Context) { wegrowUpdatePeriod(c, a) })
	secured.GET("/wegrow/activities", func(c *gin.Context) { wegrowActivities(c, a) })
	secured.POST("/wegrow/activities", func(c *gin.Context) { wegrowCreateActivity(c, a) })
	secured.PATCH("/wegrow/activities/:id", func(c *gin.Context) { wegrowUpdateActivity(c, a, c.Param("id")) })
	secured.GET("/wegrow/submissions", func(c *gin.Context) { wegrowSubmissions(c, a) })
	secured.POST("/wegrow/submissions", func(c *gin.Context) { wegrowCreateSubmission(c, a) })
	secured.POST("/wegrow/evidence", func(c *gin.Context) { wegrowUploadEvidence(c, a) })
	secured.GET("/wegrow/submissions/:id", func(c *gin.Context) { wegrowSubmission(c, a, c.Param("id")) })
	secured.POST("/wegrow/submissions/:id/resubmit", func(c *gin.Context) { wegrowResubmitSubmission(c, a, c.Param("id")) })
	secured.POST("/wegrow/submissions/:id/approve", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), wegrowStatusApproved) })
	secured.POST("/wegrow/submissions/:id/reject", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), wegrowStatusRejected) })
	secured.POST("/wegrow/submissions/:id/request-revision", func(c *gin.Context) { wegrowDecision(c, a, c.Param("id"), wegrowStatusNeedRevision) })
	secured.GET("/wegrow/leaderboard", func(c *gin.Context) { wegrowLeaderboard(c, a) })
	secured.GET("/wegrow/report", func(c *gin.Context) { wegrowReport(c, a) })
	secured.GET("/wegrow/export", func(c *gin.Context) { wegrowExport(c, a) })
	secured.GET("/wegrow/cutoff", func(c *gin.Context) { wegrowCutoff(c, a) })
	secured.PATCH("/wegrow/cutoff", func(c *gin.Context) { wegrowUpdateCutoff(c, a) })
	return r
}

type adminUser struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	EmployeeName     string   `json:"employeeName"`
	EmployeeCode     string   `json:"employeeCode"`
	Email            string   `json:"email"`
	Department       string   `json:"department"`
	BranchID         *string  `json:"branchId"`
	BranchName       string   `json:"branchName"`
	Status           string   `json:"status"`
	SystemManaged    bool     `json:"systemManaged"`
	ActivationStatus string   `json:"activationStatus"`
	EmployeeID       *string  `json:"employeeId"`
	EmploymentType   string   `json:"employmentType"`
	EmploymentStatus string   `json:"employmentStatus"`
	Roles            []string `json:"roles"`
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
	BranchName              string     `json:"branchName"`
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
	err := a.DB.QueryRowContext(c, `SELECT m.id,m.request_number,m.owner_id,m.hiring_manager_id,u.name,m.google_meet_email,m.division,m.position,m.branch_id,COALESCE(b.name,''),m.headcount,m.job_type,m.urgency,m.reason,m.required_qualification,m.additional_qualification,m.responsibility,m.approval_status,m.recruitment_status,m.recruitment_stage,m.close_reason,m.version,m.submitted_at,m.updated_at FROM manpower_requests m JOIN users u ON u.id=m.hiring_manager_id LEFT JOIN branches b ON b.id=m.branch_id WHERE m.id=$1`, id).Scan(&m.ID, &m.RequestNumber, &m.OwnerID, &m.HiringManagerID, &m.HiringManagerName, &m.GoogleMeetEmail, &m.Division, &m.Position, &m.BranchID, &m.BranchName, &m.Headcount, &m.JobType, &m.Urgency, &m.Reason, &m.RequiredQualification, &m.AdditionalQualification, &m.Responsibility, &m.ApprovalStatus, &m.RecruitmentStatus, &m.RecruitmentStage, &m.CloseReason, &m.Version, &m.SubmittedAt, &m.UpdatedAt)
	return m, err
}
func manpowerAllowed(a *auth.Service, u auth.User, m manpowerRequest, perm string) bool {
	return m.OwnerID == u.ID && a.Can(u, "manpower.read_own") && a.Can(u, "manpower.create") || a.Can(u, perm)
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
	view := c.DefaultQuery("view", "own")
	if view != "own" && view != "all" && view != "review" {
		fail(c, 400, "View manpower tidak valid.")
		return
	}
	review := view == "review"
	reviewer := a.Can(u, "manpower.review")
	if review && !a.Can(u, "manpower.read_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if view == "all" && !reviewer {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if view == "own" && (!a.Can(u, "manpower.read_own") || !a.Can(u, "manpower.create")) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	year := strings.TrimSpace(c.Query("year"))
	month := strings.TrimSpace(c.Query("month"))
	urgency := strings.TrimSpace(c.Query("urgency"))
	stage := strings.TrimSpace(c.Query("stage"))
	status := strings.TrimSpace(c.Query("status"))
	branchId := strings.TrimSpace(c.Query("branchId"))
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
	where := "WHERE (lower(position) LIKE $1 OR lower(request_number) LIKE $1 OR lower(division) LIKE $1 OR EXISTS(SELECT 1 FROM users hu WHERE hu.id=manpower_requests.hiring_manager_id AND lower(hu.name) LIKE $1))"
	add := func(condition string, value any) {
		args = append(args, value)
		where += " AND " + condition + " $" + strconv.Itoa(len(args))
	}
	if review {
		args = append(args, u.ID)
		where += " AND owner_id<>$" + strconv.Itoa(len(args))
		where += " AND approval_status = 'Not Reviewed Yet'"
	} else if view == "all" {
		args = append(args, u.ID)
		where += " AND (approval_status<>'Draft' OR owner_id=$" + strconv.Itoa(len(args)) + ")"
	} else {
		args = append(args, u.ID)
		where += " AND owner_id=$" + strconv.Itoa(len(args))
	}
	optionRows, optionErr := a.DB.QueryContext(c, `SELECT DISTINCT EXTRACT(YEAR FROM submitted_at)::int, EXTRACT(MONTH FROM submitted_at)::int, recruitment_stage FROM manpower_requests `+where, args...)
	if optionErr != nil {
		writeError(c, optionErr)
		return
	}
	yearSet, monthSet, stageSet := map[int]bool{}, map[int]bool{}, map[string]bool{}
	for optionRows.Next() {
		var y, month sql.NullInt64
		var stage string
		if err := optionRows.Scan(&y, &month, &stage); err != nil {
			optionRows.Close()
			writeError(c, err)
			return
		}
		if y.Valid {
			yearSet[int(y.Int64)] = true
		}
		if month.Valid {
			monthSet[int(month.Int64)] = true
		}
		if stage != "" {
			stageSet[stage] = true
		}
	}
	if err := optionRows.Err(); err != nil {
		optionRows.Close()
		writeError(c, err)
		return
	}
	optionRows.Close()
	years, months, stages := []int{}, []int{}, []string{}
	for y := range yearSet {
		years = append(years, y)
	}
	for month := range monthSet {
		months = append(months, month)
	}
	for stage := range stageSet {
		stages = append(stages, stage)
	}
	sort.Ints(years)
	sort.Ints(months)
	sort.Strings(stages)
	type manpowerBranchOption struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	branches := []manpowerBranchOption{}
	branchRows, branchErr := a.DB.QueryContext(c, `SELECT DISTINCT b.id, b.name FROM manpower_requests JOIN branches b ON b.id=manpower_requests.branch_id `+where+` ORDER BY b.name ASC`, args...)
	if branchErr != nil {
		writeError(c, branchErr)
		return
	}
	for branchRows.Next() {
		var item manpowerBranchOption
		if err := branchRows.Scan(&item.ID, &item.Name); err != nil {
			branchRows.Close()
			writeError(c, err)
			return
		}
		branches = append(branches, item)
	}
	if err := branchRows.Err(); err != nil {
		branchRows.Close()
		writeError(c, err)
		return
	}
	branchRows.Close()
	if branchId != "" {
		add("branch_id=", branchId)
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
		if status == "Not Reviewed Yet" || status == "Need Revision" || status == "Draft" {
			add("approval_status=", status)
		} else if status == "Rejected" {
			where += " AND (approval_status='Rejected' OR (approval_status='On Progress Hiring' AND recruitment_status='Rejected'))"
		} else {
			add("recruitment_status=", status)
			where += " AND approval_status='On Progress Hiring'"
		}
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
		NotReviewed int `json:"notReviewed"`
		OnProgress  int `json:"onProgress"`
		Success     int `json:"success"`
		Rejected    int `json:"rejected"`
		Hold        int `json:"hold"`
		Closed      int `json:"closed"`
	}
	if err := a.DB.QueryRowContext(c, `SELECT count(*) FILTER(WHERE approval_status='Not Reviewed Yet'),count(*) FILTER(WHERE approval_status='On Progress Hiring' AND recruitment_status='On Progress Hiring'),count(*) FILTER(WHERE approval_status='On Progress Hiring' AND recruitment_status='Success'),count(*) FILTER(WHERE approval_status='Rejected' OR (approval_status='On Progress Hiring' AND recruitment_status='Rejected')),count(*) FILTER(WHERE approval_status='On Progress Hiring' AND recruitment_status='On Hold'),count(*) FILTER(WHERE approval_status='On Progress Hiring' AND recruitment_status='Closed') FROM manpower_requests `+where, args...).Scan(&counts.NotReviewed, &counts.OnProgress, &counts.Success, &counts.Rejected, &counts.Hold, &counts.Closed); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items, "counts": gin.H{"total": total, "open": counts.OnProgress, "hold": counts.Hold, "closed": counts.Closed, "notReviewed": counts.NotReviewed, "onProgress": counts.OnProgress, "success": counts.Success, "rejected": counts.Rejected}, "filterOptions": gin.H{"years": years, "months": months, "stages": stages, "branches": branches}, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}})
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
	p.HiringManagerID = &u.ID
	p.HiringManagerName = u.Name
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
	if p.ApprovalStatus == "Not Reviewed Yet" {
		status = "Not Reviewed Yet"
	}
	var submitted any
	if status == "Not Reviewed Yet" {
		submitted = time.Now()
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(c, `INSERT INTO manpower_requests(id,request_number,owner_id,hiring_manager_id,google_meet_email,division,position,branch_id,headcount,job_type,urgency,reason,required_qualification,additional_qualification,responsibility,approval_status,recruitment_status,recruitment_stage,submitted_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'On Progress Hiring','Sourcing',$17)`, id, number, u.ID, p.HiringManagerID, p.GoogleMeetEmail, p.Division, p.Position, p.BranchID, p.Headcount, p.JobType, p.Urgency, p.Reason, p.RequiredQualification, p.AdditionalQualification, p.Responsibility, status, submitted)
	if err != nil {
		writeError(c, err)
		return
	}
	p.ID, p.RequestNumber, p.OwnerID = id, number, u.ID
	p.ApprovalStatus, p.RecruitmentStatus, p.RecruitmentStage = status, "On Progress Hiring", "Sourcing"
	p.Version = 1
	if err = writeManpowerAudit(c, tx, u.ID, u.Name, "manpower.draft_created", manpowerRequest{}, p, ""); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	m, _ := scanManpower(c, a, id)
	ok(c, m)
}
func updateManpower(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "manpower.create") {
		fail(c, 403, "Hanya Line Manager yang dapat mengajukan Manpower.")
		return
	}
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
	p.HiringManagerID = &u.ID
	p.HiringManagerName = u.Name
	if p.BranchID != nil && *p.BranchID == "" {
		p.BranchID = nil
	}
	if m.ApprovalStatus == "Need Revision" {
		if err = validateManpower(c, a, p); err != nil {
			fail(c, 400, err.Error())
			return
		}
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(c, `UPDATE manpower_requests SET hiring_manager_id=$2,google_meet_email=$3,division=$4,position=$5,branch_id=$6,headcount=$7,job_type=$8,urgency=$9,reason=$10,required_qualification=$11,additional_qualification=$12,responsibility=$13,version=version+1,updated_at=now() WHERE id=$1 AND version=$14 AND approval_status IN ('Draft','Need Revision')`, id, p.HiringManagerID, p.GoogleMeetEmail, p.Division, p.Position, p.BranchID, p.Headcount, p.JobType, p.Urgency, p.Reason, p.RequiredQualification, p.AdditionalQualification, p.Responsibility, m.Version)
	if err != nil {
		writeError(c, err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		fail(c, 409, "Request sudah berubah; muat ulang sebelum mengedit.")
		return
	}
	after := m
	after.Version++
	after.HiringManagerID, after.HiringManagerName = p.HiringManagerID, p.HiringManagerName
	after.GoogleMeetEmail, after.Division, after.Position, after.BranchID = p.GoogleMeetEmail, p.Division, p.Position, p.BranchID
	after.Headcount, after.JobType, after.Urgency, after.Reason = p.Headcount, p.JobType, p.Urgency, p.Reason
	after.RequiredQualification, after.AdditionalQualification, after.Responsibility = p.RequiredQualification, p.AdditionalQualification, p.Responsibility
	action := "manpower.draft_updated"
	if m.ApprovalStatus == "Need Revision" {
		action = "manpower.revision_updated"
	}
	if err = writeManpowerAudit(c, tx, u.ID, u.Name, action, m, after, ""); err != nil {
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
func submitManpower(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "manpower.create") {
		fail(c, 403, "Hanya Line Manager yang dapat mengajukan Manpower.")
		return
	}
	m, err := scanManpower(c, a, id)
	if err != nil {
		fail(c, 404, "Manpower request tidak ditemukan.")
		return
	}
	if m.OwnerID != u.ID || !(m.ApprovalStatus == "Draft" || m.ApprovalStatus == "Need Revision" || m.ApprovalStatus == "Not Reviewed Yet") {
		fail(c, 409, "Request tidak dapat disubmit pada status ini.")
		return
	}
	if m.ApprovalStatus == "Not Reviewed Yet" {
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
	res, err := tx.ExecContext(c, `UPDATE manpower_requests SET approval_status='Not Reviewed Yet',submitted_at=COALESCE(submitted_at,now()),version=version+1,updated_at=now() WHERE id=$1 AND version=$2 AND approval_status IN ('Draft','Need Revision')`, id, m.Version)
	if err != nil {
		writeError(c, err)
		return
	}
	changed, _ := res.RowsAffected()
	if changed != 1 {
		fail(c, 409, "Request sudah berubah atau dikirim; muat ulang halaman.")
		return
	}
	after := m
	after.Version++
	after.ApprovalStatus = "Not Reviewed Yet"
	action := "manpower.submitted"
	if m.ApprovalStatus == "Need Revision" {
		action = "manpower.resubmitted"
	}
	if err = writeManpowerAudit(c, tx, u.ID, u.Name, action, m, after, ""); err != nil {
		writeError(c, err)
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
		if reviewerID == m.OwnerID {
			continue
		}
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'manpower_review','Manpower request perlu direview',$3,$4) ON CONFLICT DO NOTHING`, ksuid.New().String(), reviewerID, u.Name+" mengajukan Manpower Request "+m.RequestNumber+" untuk posisi "+m.Position+". Mohon ditinjau.", "/manpower/"+m.ID+"?view=review"); err != nil {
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
	if m.OwnerID == u.ID {
		fail(c, 403, "Pemohon tidak dapat memverifikasi pengajuan sendiri.")
		return
	}
	if p.Action == "reject" && len([]rune(strings.TrimSpace(p.Note))) < 5 {
		fail(c, 400, "Alasan minimal 5 karakter.")
		return
	}
	to := ""
	switch p.Action {
	case "approve":
		if m.ApprovalStatus != "Not Reviewed Yet" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "On Progress Hiring"
	case "reject":
		if m.ApprovalStatus != "Not Reviewed Yet" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		to = "Rejected"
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
	after := m
	after.Version++
	after.ApprovalStatus = to
	auditAction := map[string]string{"approve": "manpower.approved", "reject": "manpower.rejected"}[p.Action]
	if err = writeManpowerAudit(c, tx, u.ID, u.Name, auditAction, m, after, p.Note); err != nil {
		writeError(c, err)
		return
	}
	if to != "" {
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'manpower_update','Status manpower request diperbarui',$3,$4)`, ksuid.New().String(), m.OwnerID, notificationBody("Manpower Request", m.RequestNumber+" untuk posisi "+m.Position, to, u.Name, p.Note), "/manpower/"+m.ID); err != nil {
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
	perm := map[string]string{"next_stage": "manpower.progress", "hold": "manpower.hold", "continue": "manpower.hold", "close": "manpower.close", "success": "manpower.progress", "reject": "manpower.progress"}[p.Action]
	if perm == "" || !a.Can(u, perm) {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	toStatus, toStage := m.RecruitmentStatus, m.RecruitmentStage
	event := p.Action
	if (p.Action == "success" || p.Action == "reject" || p.Action == "hold" || p.Action == "close") && len([]rune(strings.TrimSpace(p.Reason))) < 5 {
		fail(c, 400, "Alasan minimal 5 karakter.")
		return
	}
	if m.ApprovalStatus != "On Progress Hiring" {
		fail(c, 409, "Recruitment hanya dapat diproses setelah approval.")
		return
	}
	switch p.Action {
	case "success", "reject":
		if m.RecruitmentStatus != "On Progress Hiring" && m.RecruitmentStatus != "On Hold" {
			fail(c, 409, "Transisi tidak valid.")
			return
		}
		if p.Action == "success" {
			toStatus = "Success"
		} else {
			toStatus = "Rejected"
		}
	case "next_stage":
		if m.RecruitmentStatus != "On Progress Hiring" {
			fail(c, 409, "Position tidak sedang On Progress Hiring.")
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
		if m.RecruitmentStatus != "On Progress Hiring" {
			fail(c, 409, "Position tidak sedang On Progress Hiring.")
			return
		}
		toStatus = "On Hold"
	case "continue":
		if m.RecruitmentStatus != "On Hold" {
			fail(c, 409, "Position tidak sedang On Hold.")
			return
		}
		toStatus = "On Progress Hiring"
	case "close":
		if (m.RecruitmentStatus != "On Progress Hiring" && m.RecruitmentStatus != "On Hold") || strings.TrimSpace(p.Reason) == "" {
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
	after := m
	after.Version++
	after.RecruitmentStatus, after.RecruitmentStage = toStatus, toStage
	if toStatus == "Closed" {
		after.CloseReason = p.Reason
	}
	auditAction := map[string]string{"next_stage": "manpower.stage_advanced", "hold": "manpower.held", "continue": "manpower.continued", "close": "manpower.closed", "success": "manpower.succeeded", "reject": "manpower.recruitment_rejected"}[p.Action]
	if err = writeManpowerAudit(c, tx, u.ID, u.Name, auditAction, m, after, p.Reason); err != nil {
		writeError(c, err)
		return
	}
	notifyStatus := to
	if p.Action == "continue" {
		notifyStatus = "Resumed"
	}
	if m.OwnerID != "" && notifyStatus != "" {
		if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,'manpower_update','Status manpower request diperbarui',$3,$4)`, ksuid.New().String(), m.OwnerID, notificationBody("Manpower Request", m.RequestNumber+" untuk posisi "+m.Position, notifyStatus, u.Name, p.Reason), "/manpower/"+m.ID); err != nil {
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
func scanAdminUser(c *gin.Context, a *auth.Service, id string) (adminUser, error) {
	u := adminUser{Roles: []string{}}
	err := a.DB.QueryRowContext(c, `SELECT u.id,u.name,COALESCE(d.full_name,u.name),COALESCE(d.employee_code,''),u.email,COALESCE(u.department,''),u.branch_id,COALESCE(b.name,''),u.status,u.system_managed,u.activation_status,d.id,COALESCE(d.employment_type,''),COALESCE(d.employment_status,'') FROM users u LEFT JOIN branches b ON b.id=u.branch_id LEFT JOIN employee_directory d ON d.linked_user_id=u.id AND d.deleted_at IS NULL WHERE u.id=$1`, id).Scan(&u.ID, &u.Name, &u.EmployeeName, &u.EmployeeCode, &u.Email, &u.Department, &u.BranchID, &u.BranchName, &u.Status, &u.SystemManaged, &u.ActivationStatus, &u.EmployeeID, &u.EmploymentType, &u.EmploymentStatus)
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
	role := strings.TrimSpace(c.Query("role"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if limit < 1 || limit > 100 {
		limit = 25
	}
	like := "%" + strings.ToLower(q) + "%"
	if q == "" && c.Query("summary") == "true" {
		var total, active int
		if err := a.DB.QueryRowContext(c, `SELECT count(*),count(*) FILTER (WHERE status='Active') FROM users`).Scan(&total, &active); err != nil {
			writeError(c, err)
			return
		}
		ok(c, gin.H{"total": total, "active": active})
		return
	}
	args := []any{like}
	where := "WHERE (lower(name) LIKE $1 OR lower(email) LIKE $1)"
	if status != "" {
		args = append(args, status)
		where += " AND status=$" + strconv.Itoa(len(args))
	}
	if role != "" {
		args = append(args, role)
		where += " AND EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id=ur.role_id WHERE ur.user_id=users.id AND r.role_key=$" + strconv.Itoa(len(args)) + ")"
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
func updateUser(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name       *string `json:"name"`
		Email      *string `json:"email"`
		Department *string `json:"department"`
		BranchID   *string `json:"branchId"`
		Status     *string `json:"status"`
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
	var before adminUser
	var beforeErr error
	before, beforeErr = scanAdminUser(c, a, id)
	if beforeErr != nil {
		writeError(c, beforeErr)
		return
	}
	var linked bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM employee_directory WHERE linked_user_id=$1 AND deleted_at IS NULL)`, id).Scan(&linked); err != nil {
		writeError(c, err)
		return
	}
	if linked && ((p.Name != nil && *p.Name != before.Name) || (p.Email != nil && !strings.EqualFold(strings.TrimSpace(*p.Email), before.Email)) || (p.Department != nil && *p.Department != before.Department) || (p.BranchID != nil && *p.BranchID != valueOrEmpty(before.BranchID))) {
		fail(c, 409, "Data identitas akun mengikuti Employee Directory. Ubah dari profil karyawan.")
		return
	}
	if p.Status != nil && *p.Status == "Active" && (before.ActivationStatus == "failed" || before.ActivationStatus == "pending") {
		fail(c, 409, "Kirim ulang aktivasi sebelum mengaktifkan akun.")
		return
	}
	if p.Email != nil {
		*p.Email = strings.ToLower(strings.TrimSpace(*p.Email))
		if _, err := mail.ParseAddress(*p.Email); err != nil {
			fail(c, 400, "Format email tidak valid.")
			return
		}
	}
	if p.Status != nil && *p.Status != "Active" && *p.Status != "Inactive" {
		fail(c, 400, "Status user tidak valid.")
		return
	}
	if p.BranchID != nil && *p.BranchID != "" {
		var active bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1 AND status='Active')`, *p.BranchID).Scan(&active); err != nil || !active {
			fail(c, 400, "Branch harus aktif.")
			return
		}
	}
	_, err := a.DB.ExecContext(c, `UPDATE users SET name=COALESCE($2,name),email=COALESCE(lower($3),email),department=COALESCE($4,department),branch_id=COALESCE($5,branch_id),status=COALESCE($6,status),updated_at=now() WHERE id=$1`, id, p.Name, p.Email, p.Department, p.BranchID, p.Status)
	if err != nil {
		if strings.Contains(err.Error(), "users_email_normalized_uq") {
			fail(c, 409, "Email sudah digunakan.")
			return
		}
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	u, _ := scanAdminUser(c, a, id)
	beforeData, _ := json.Marshal(before)
	afterData, _ := json.Marshal(u)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'user.updated','system_admin','user',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, beforeData, afterData, auditDisplaySummary(actor.Name, "user.updated", "user", id, u.Name, beforeData, afterData))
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
	var before adminUser
	var beforeErr error
	before, beforeErr = scanAdminUser(c, a, id)
	if beforeErr != nil {
		writeError(c, beforeErr)
		return
	}
	if status == "Active" && (before.ActivationStatus == "failed" || before.ActivationStatus == "pending") {
		fail(c, 409, "Kirim ulang aktivasi sebelum mengaktifkan akun.")
		return
	}
	if status == "Active" && before.EmployeeID != nil && before.EmploymentStatus != "Active" {
		fail(c, 409, "Employee harus berstatus Active sebelum akun dapat diaktifkan kembali.")
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE users SET status=$2,updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		writeError(c, err)
		return
	}
	if status == "Inactive" {
		_, _ = a.DB.ExecContext(c, `DELETE FROM sessions WHERE user_id=$1`, id)
	}
	actor, _ := current(c)
	u, _ := scanAdminUser(c, a, id)
	beforeData, _ := json.Marshal(before)
	afterData, _ := json.Marshal(u)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'user.status_changed','system_admin','user',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, beforeData, afterData, auditDisplaySummary(actor.Name, "user.status_changed", "user", id, u.Name, beforeData, afterData))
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
	var targetName string
	if err = tx.QueryRowContext(c, `SELECT name FROM users WHERE id=$1`, id).Scan(&targetName); err != nil {
		writeError(c, err)
		return
	}
	roleData, _ := json.Marshal(p.Roles)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'user.roles_changed','system_admin','user',$3,$4,$5)`, ksuid.New().String(), actor.ID, id, roleData, auditDisplaySummary(actor.Name, "user.roles_changed", "user", id, targetName, nil, roleData))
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
	rows, err := a.DB.QueryContext(c, `SELECT r.id,r.role_key,r.name,r.description,r.is_system_default,r.is_assignable,count(ur.user_id) FROM roles r LEFT JOIN user_roles ur ON ur.role_id=r.id GROUP BY r.id ORDER BY r.is_system_default DESC,r.name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, key, name, desc string
		var sys, assign bool
		var assignedUsers int
		if rows.Scan(&id, &key, &name, &desc, &sys, &assign, &assignedUsers) != nil {
			continue
		}
		items = append(items, gin.H{"id": id, "key": key, "name": name, "description": desc, "systemDefault": sys, "assignable": assign, "assignedUsers": assignedUsers})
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
	after, _ := json.Marshal(gin.H{"name": p.Name, "description": p.Description})
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'role.created','system_admin','role',$3,$4,$5)`, ksuid.New().String(), actor.ID, id, after, auditDisplaySummary(actor.Name, "role.created", "role", id, p.Name, nil, after))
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
	var beforeName, beforeDescription string
	if err := a.DB.QueryRowContext(c, `SELECT name,description FROM roles WHERE id=$1`, id).Scan(&beforeName, &beforeDescription); err != nil {
		writeError(c, err)
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE roles SET name=COALESCE($2,name),description=COALESCE($3,description) WHERE id=$1`, id, p.Name, p.Description)
	if err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	before, _ := json.Marshal(gin.H{"name": beforeName, "description": beforeDescription})
	after, _ := json.Marshal(gin.H{"name": p.Name, "description": p.Description})
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'role.updated','system_admin','role',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, before, after, auditDisplaySummary(actor.Name, "role.updated", "role", id, beforeName, before, after))
	listRoles(c, a)
}

func deleteRole(c *gin.Context, a *auth.Service, id string) {
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var key, name string
	var systemDefault bool
	if err := tx.QueryRowContext(c, `SELECT role_key,name,is_system_default FROM roles WHERE id=$1 FOR UPDATE`, id).Scan(&key, &name, &systemDefault); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(c, 404, "Role tidak ditemukan atau sudah dihapus.")
			return
		}
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	if systemDefault || key == "superadmin" {
		_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'role.delete_rejected','system_admin','role',$3,$4,$5)`, ksuid.New().String(), actor.ID, id, []byte(`{"result":"rejected","reason":"system_default"}`), auditDisplaySummary(actor.Name, "role.delete_rejected", "role", id, name, nil, nil))
		_ = tx.Commit()
		fail(c, 409, "System Default role tidak dapat dihapus.")
		return
	}
	rows, err := tx.QueryContext(c, `SELECT u.id,u.name,u.email FROM user_roles ur JOIN users u ON u.id=ur.user_id WHERE ur.role_id=$1 ORDER BY u.name`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	members := []gin.H{}
	for rows.Next() {
		var userID, memberName, email string
		if err := rows.Scan(&userID, &memberName, &email); err != nil {
			rows.Close()
			writeError(c, err)
			return
		}
		members = append(members, gin.H{"id": userID, "name": memberName, "email": email})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(c, err)
		return
	}
	rows.Close()
	if len(members) > 0 {
		before, _ := json.Marshal(gin.H{"name": name, "memberCount": len(members), "result": "rejected"})
		_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'role.delete_rejected','system_admin','role',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, before, []byte(`{"result":"rejected","reason":"role_in_use"}`), fmt.Sprintf("%s gagal menghapus role %s karena masih digunakan oleh %d akun.", actor.Name, name, len(members)))
		if err := tx.Commit(); err != nil {
			writeError(c, err)
			return
		}
		c.AbortWithStatusJSON(409, envelope{409, "Role masih ditetapkan pada akun. Pindahkan anggota melalui HR008 terlebih dahulu.", gin.H{"reason": "role_in_use", "memberCount": len(members), "members": members}, gin.H{"message": "Role masih ditetapkan pada akun."}})
		return
	}
	before, _ := json.Marshal(gin.H{"name": name, "key": key, "result": "deleted"})
	if _, err := tx.ExecContext(c, `DELETE FROM roles WHERE id=$1 AND is_system_default=false`, id); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
			fail(c, 409, "Role baru saja ditetapkan pada akun. Hapus assignment melalui HR008 terlebih dahulu.")
			return
		}
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'role.deleted','system_admin','role',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, before, []byte(`{"result":"deleted"}`), fmt.Sprintf("%s menghapus role %s.", actor.Name, name))
	if err != nil {
		writeError(c, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "name": name, "deleted": true})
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

func getRolePermissions(c *gin.Context, a *auth.Service, id string) {
	rows, err := a.DB.QueryContext(c, `SELECT p.permission_key FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id WHERE rp.role_id=$1 ORDER BY p.permission_key`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var key string
		if rows.Scan(&key) == nil {
			items = append(items, key)
		}
	}
	ok(c, gin.H{"roleId": id, "permissionKeys": items})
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
	id := ksuid.New().String()
	_, err := a.DB.ExecContext(c, `INSERT INTO divisions(id,code,name,status) VALUES($1,$2,$3,$4)`, id, strings.ToUpper(strings.TrimSpace(p.Code)), strings.TrimSpace(p.Name), status)
	if err != nil {
		fail(c, 409, "Code atau nama division sudah digunakan.")
		return
	}
	actor, _ := current(c)
	after, _ := json.Marshal(gin.H{"code": p.Code, "name": p.Name, "status": status})
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'division.created','system_admin','division',$3,$4,$5)`, ksuid.New().String(), actor.ID, id, after, auditDisplaySummary(actor.Name, "division.created", "division", id, p.Name, nil, after))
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
	var before []byte
	if err := a.DB.QueryRowContext(c, `SELECT json_build_object('code',code,'name',name,'status',status) FROM divisions WHERE id=$1`, id).Scan(&before); err != nil {
		fail(c, 404, "Divisi tidak ditemukan.")
		return
	}
	_, err := a.DB.ExecContext(c, `UPDATE divisions SET name=COALESCE($2,name),status=COALESCE($3,status),updated_at=now() WHERE id=$1`, id, p.Name, p.Status)
	if err != nil {
		writeError(c, err)
		return
	}
	actor, _ := current(c)
	var after []byte
	_ = a.DB.QueryRowContext(c, `SELECT json_build_object('code',code,'name',name,'status',status) FROM divisions WHERE id=$1`, id).Scan(&after)
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'division.updated','system_admin','division',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, before, after, auditDisplaySummary(actor.Name, "division.updated", "division", id, "", before, after))
	listDivisions(c, a)
}
func listBranches(c *gin.Context, a *auth.Service) {
	q := strings.TrimSpace(strings.ToLower(c.Query("q")))
	status := strings.TrimSpace(c.Query("status"))
	args := []any{"%" + q + "%"}
	where := "WHERE (lower(b.code) LIKE $1 OR lower(b.name) LIKE $1)"
	if status == "Active" || status == "Inactive" {
		args = append(args, status)
		where += " AND b.status=$2"
	}
	rows, err := a.DB.QueryContext(c, `SELECT b.id,b.code,b.name,b.status,(SELECT count(*) FROM employee_directory d WHERE d.branch_id=b.id AND d.employment_status='Active' AND d.deleted_at IS NULL),b.description,b.schedule_type,COALESCE(to_char(b.fixed_start,'HH24:MI'),''),COALESCE(to_char(b.fixed_end,'HH24:MI'),''),b.fixed_days,l.latitude,l.longitude,l.radius_m FROM branches b LEFT JOIN attendance_locations l ON l.branch_id=b.id `+where+` ORDER BY b.name`, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, status string
		var employeeCount int
		var description, scheduleType, fixedStart, fixedEnd string
		var days []int64
		var latitude, longitude sql.NullFloat64
		var radius sql.NullInt64
		if rows.Scan(&id, &code, &name, &status, &employeeCount, &description, &scheduleType, &fixedStart, &fixedEnd, pq.Array(&days), &latitude, &longitude, &radius) == nil {
			items = append(items, gin.H{"id": id, "code": code, "name": name, "status": status, "employeeCount": employeeCount, "description": description, "scheduleType": scheduleType, "fixedStart": fixedStart, "fixedEnd": fixedEnd, "fixedDays": days, "latitude": latitude.Float64, "longitude": longitude.Float64, "radiusM": radius.Int64, "locationConfigured": latitude.Valid})
		}
	}
	ok(c, items)
}
func createBranch(c *gin.Context, a *auth.Service) {
	var p struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Status string `json:"status"`
		branchSettings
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
	if status != "Active" && status != "Inactive" {
		fail(c, 400, "Status branch tidak valid.")
		return
	}
	if message := validateBranchSettings(p.branchSettings, true); message != "" {
		fail(c, 400, message)
		return
	}
	actor, _ := current(c)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	id := ksuid.New().String()
	var start, end any
	if p.ScheduleType != nil && *p.ScheduleType == "fixed" {
		start = *p.FixedStart
		end = *p.FixedEnd
	}
	days := []int{1, 2, 3, 4, 5}
	if p.FixedDays != nil {
		days = *p.FixedDays
	}
	_, err = tx.ExecContext(c, `INSERT INTO branches(id,code,name,status,description,schedule_type,fixed_start,fixed_end,fixed_days) VALUES($1,$2,$3,$4,$5,$6,$7::time,$8::time,$9)`, id, strings.ToUpper(strings.TrimSpace(p.Code)), strings.TrimSpace(p.Name), status, strings.TrimSpace(valueOrEmpty(p.Description)), *p.ScheduleType, start, end, pq.Array(days))
	if err != nil {
		fail(c, 409, "Kode atau nama cabang sudah digunakan.")
		return
	}
	if err = saveBranchLocation(c, tx, id, actor.ID, p.branchSettings); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'branch.created','system_admin','branch',$3,$4)`, ksuid.New().String(), actor.ID, id, auditDisplaySummary(actor.Name, "branch.created", "branch", id, p.Name, nil, nil)); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	listBranches(c, a)
}
func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
func updateBranch(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		Name   *string `json:"name"`
		Status *string `json:"status"`
		branchSettings
	}
	if !bind(c, &p) {
		return
	}
	if p.Status != nil && *p.Status != "Active" && *p.Status != "Inactive" {
		fail(c, 400, "Status branch tidak valid.")
		return
	}
	if p.Name != nil && strings.TrimSpace(*p.Name) == "" {
		fail(c, 400, "Nama branch tidak boleh kosong.")
		return
	}
	if message := validateBranchSettings(p.branchSettings, false); message != "" {
		fail(c, 400, message)
		return
	}
	// Serialize branch deactivation with employee transfers/status changes and
	// reject it while any current, non-deleted employee remains assigned here.
	if p.Status != nil && *p.Status == "Inactive" {
		tx, err := a.DB.BeginTx(c, nil)
		if err != nil {
			writeError(c, err)
			return
		}
		defer tx.Rollback()
		var branchStatus string
		if err = tx.QueryRowContext(c, `SELECT status FROM branches WHERE id=$1 FOR UPDATE`, id).Scan(&branchStatus); err != nil {
			fail(c, 404, "Branch tidak ditemukan.")
			return
		}
		var employeeCount int
		var employeeNames []string
		if err = tx.QueryRowContext(c, `SELECT count(*),COALESCE(array_agg(full_name ORDER BY full_name) FILTER (WHERE n<=5),'{}') FROM (SELECT full_name,row_number() OVER (ORDER BY full_name) n FROM employee_directory WHERE branch_id=$1 AND employment_status='Active' AND deleted_at IS NULL) active_employees`, id).Scan(&employeeCount, pq.Array(&employeeNames)); err != nil {
			writeError(c, err)
			return
		}
		if employeeCount > 0 {
			message := fmt.Sprintf("Branch tidak dapat dinonaktifkan karena masih memiliki %d employee aktif", employeeCount)
			if len(employeeNames) > 0 {
				message += ": " + strings.Join(employeeNames, ", ")
				if employeeCount > len(employeeNames) {
					message += fmt.Sprintf(" dan %d lainnya", employeeCount-len(employeeNames))
				}
			}
			message += ". Transfer atau nonaktifkan employee tersebut terlebih dahulu."
			fail(c, 409, message)
			return
		}
		// Release the branch row lock before the update transaction below.
		// Keeping this transaction open would make that update wait on its own lock.
		if err = tx.Commit(); err != nil {
			writeError(c, err)
			return
		}
	}
	var before []byte
	if err := a.DB.QueryRowContext(c, `SELECT json_build_object('code',code,'name',name,'status',status,'scheduleType',schedule_type,'description',description,'fixedStart',fixed_start,'fixedEnd',fixed_end,'fixedDays',fixed_days) FROM branches WHERE id=$1`, id).Scan(&before); err != nil {
		fail(c, 404, "Branch tidak ditemukan.")
		return
	}
	actor, _ := current(c)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var start, end any
	if p.ScheduleType != nil && *p.ScheduleType == "fixed" {
		start = *p.FixedStart
		end = *p.FixedEnd
	}
	var days any
	if p.FixedDays != nil {
		days = pq.Array(*p.FixedDays)
	}
	_, err = tx.ExecContext(c, `UPDATE branches SET name=COALESCE($2,name),status=COALESCE($3,status),description=COALESCE($4,description),schedule_type=COALESCE($5,schedule_type),fixed_start=COALESCE($6::time,fixed_start),fixed_end=COALESCE($7::time,fixed_end),fixed_days=COALESCE($8::integer[],fixed_days),fixed_effective_date=CASE WHEN $5::text IS NOT NULL THEN CURRENT_DATE+1 ELSE fixed_effective_date END,updated_at=now() WHERE id=$1`, id, p.Name, p.Status, p.Description, p.ScheduleType, start, end, days)
	if err != nil {
		fail(c, 409, "Nama cabang sudah digunakan atau pengaturan tidak valid.")
		return
	}
	if p.ScheduleType != nil {
		if _, err = tx.ExecContext(c, `DELETE FROM attendance_shifts WHERE branch_id=$1 AND source='fixed' AND work_date>=CURRENT_DATE+1`, id); err != nil {
			writeError(c, err)
			return
		}
	}
	if err = saveBranchLocation(c, tx, id, actor.ID, p.branchSettings); err != nil {
		writeError(c, err)
		return
	}
	var after []byte
	_ = tx.QueryRowContext(c, `SELECT json_build_object('code',code,'name',name,'status',status,'scheduleType',schedule_type,'description',description,'fixedStart',fixed_start,'fixedEnd',fixed_end,'fixedDays',fixed_days) FROM branches WHERE id=$1`, id).Scan(&after)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,$3,'system_admin','branch',$4,$5,$6,$7)`, ksuid.New().String(), actor.ID, "branch.updated", id, before, after, auditDisplaySummary(actor.Name, "branch.updated", "branch", id, "", before, after)); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	listBranches(c, a)
}

func auditActionLabel(action string) string {
	switch action {
	case "branch.updated", "division.updated", "user.updated", "role.updated":
		return "Mengubah data"
	case "branch.created", "division.created", "user.created", "role.created":
		return "Membuat"
	case "role.permissions_changed":
		return "Mengubah izin"
	case "role.users_assigned":
		return "Memberikan role"
	case "user.roles_changed":
		return "Mengubah role"
	case "user.status_changed":
		return "Mengubah status"
	case "attendance.shift_saved":
		return "Menyimpan shift"
	case "attendance.shifts_imported":
		return "Mengimpor shift"
	case "attendance.shift_published":
		return "Menerbitkan shift"
	case "attendance.correction_requested":
		return "Mengajukan koreksi"
	case "attendance.correction_decided":
		return "Memutuskan koreksi"
	case "wegrow.submitted":
		return "Mengajukan aktivitas"
	case "wegrow.resubmitted":
		return "Mengirim ulang aktivitas"
	case "wegrow.approved":
		return "Menyetujui aktivitas"
	case "wegrow.rejected":
		return "Menolak aktivitas"
	case "wegrow.need_revision":
		return "Meminta revisi"
	case "manpower.draft_created":
		return "Membuat draft Manpower"
	case "manpower.draft_updated":
		return "Mengubah draft Manpower"
	case "manpower.revision_updated":
		return "Merevisi Manpower"
	case "manpower.submitted", "manpower.resubmitted":
		return "Mengajukan Manpower"
	case "manpower.review_started":
		return "Meninjau Manpower"
	case "manpower.approved":
		return "Menyetujui Manpower"
	case "manpower.rejected":
		return "Menolak Manpower"
	case "manpower.revision_requested":
		return "Meminta revisi Manpower"
	case "manpower.stage_advanced":
		return "Memajukan tahap recruitment"
	case "manpower.held":
		return "Menunda recruitment"
	case "manpower.continued":
		return "Melanjutkan recruitment"
	case "manpower.closed":
		return "Menutup recruitment"
	default:
		return strings.ReplaceAll(strings.ReplaceAll(action, ".", " "), "_", " ")
	}
}
func setRolePermissions(c *gin.Context, a *auth.Service, id string) {
	var p struct {
		PermissionKeys []string `json:"permissionKeys"`
	}
	if !bind(c, &p) {
		return
	}
	var system bool
	var roleName string
	if err := a.DB.QueryRowContext(c, `SELECT is_system_default,name FROM roles WHERE id=$1`, id).Scan(&system, &roleName); err != nil {
		fail(c, 404, "Role tidak ditemukan.")
		return
	}
	if system {
		fail(c, 409, "Permission System Default role tidak dapat diubah.")
		return
	}
	old := []string{}
	oldRows, _ := a.DB.QueryContext(c, `SELECT p.permission_key FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id WHERE rp.role_id=$1 ORDER BY p.permission_key`, id)
	if oldRows != nil {
		defer oldRows.Close()
		for oldRows.Next() {
			var key string
			if oldRows.Scan(&key) == nil {
				old = append(old, key)
			}
		}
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
	before, _ := json.Marshal(old)
	after, _ := json.Marshal(p.PermissionKeys)
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,'role.permissions_changed','system_admin','role',$3,$4,$5,$6)`, ksuid.New().String(), actor.ID, id, before, after, auditDisplaySummary(actor.Name, "role.permissions_changed", "role", id, roleName, before, after))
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

func assignRoleToUsers(c *gin.Context, a *auth.Service, roleID string) {
	var p struct {
		UserIDs []string `json:"userIds"`
	}
	if !bind(c, &p) {
		return
	}
	var assignable bool
	var roleKey, roleName string
	if err := a.DB.QueryRowContext(c, `SELECT is_assignable,role_key,name FROM roles WHERE id=$1`, roleID).Scan(&assignable, &roleKey, &roleName); err != nil {
		fail(c, 404, "Role tidak ditemukan.")
		return
	}
	if !assignable || roleKey == "superadmin" {
		fail(c, 409, "Role ini tidak dapat di-assign.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	for _, userID := range p.UserIDs {
		var managed bool
		if err := tx.QueryRowContext(c, `SELECT system_managed FROM users WHERE id=$1`, userID).Scan(&managed); err != nil {
			fail(c, 404, "User tidak ditemukan.")
			return
		}
		if managed {
			fail(c, 409, "User system-managed tidak dapat diubah.")
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO user_roles(user_id,role_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, userID, roleID); err != nil {
			writeError(c, err)
			return
		}
	}
	actor, _ := current(c)
	after, _ := json.Marshal(p.UserIDs)
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'role.users_assigned','system_admin','role',$3,$4,$5)`, ksuid.New().String(), actor.ID, roleID, after, auditDisplaySummary(actor.Name, "role.users_assigned", "role", roleID, roleName, nil, after)); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"roleId": roleID, "userIds": p.UserIDs})
}
func listAudit(c *gin.Context, a *auth.Service) {
	q := strings.TrimSpace(strings.ToLower(c.Query("q")))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	if limit < 1 || limit > 100 {
		limit = 25
	}
	module := strings.TrimSpace(strings.ToLower(c.Query("module")))
	action := strings.TrimSpace(strings.ToLower(c.Query("action")))
	from, to := strings.TrimSpace(c.Query("from")), strings.TrimSpace(c.Query("to"))
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			fail(c, 400, "Format tanggal mulai harus YYYY-MM-DD.")
			return
		}
	}
	if to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			fail(c, 400, "Format tanggal akhir harus YYYY-MM-DD.")
			return
		}
	}
	if from != "" && to != "" && from > to {
		fail(c, 400, "Tanggal mulai tidak boleh melewati tanggal akhir.")
		return
	}
	like := "%" + q + "%"
	filters := "(lower(e.action) LIKE $1 OR lower(e.target_type) LIKE $1 OR lower(e.target_id) LIKE $1 OR lower(e.summary) LIKE $1 OR EXISTS (SELECT 1 FROM users au WHERE au.id=e.actor_id AND lower(au.name) LIKE $1))"
	args := []any{like}
	if module != "" {
		args = append(args, module)
		filters += " AND lower(e.module)=$" + strconv.Itoa(len(args))
	}
	if action != "" {
		args = append(args, action)
		filters += " AND lower(e.action) LIKE '%' || $" + strconv.Itoa(len(args)) + " || '%'"
	}
	if from != "" {
		args = append(args, from)
		filters += " AND e.created_at >= $" + strconv.Itoa(len(args)) + "::date"
	}
	if to != "" {
		args = append(args, to)
		filters += " AND e.created_at < ($" + strconv.Itoa(len(args)) + "::date + INTERVAL '1 day')"
	}
	var total int
	if err := a.DB.QueryRowContext(c, `SELECT count(*) FROM audit_events e WHERE `+filters, args...).Scan(&total); err != nil {
		writeError(c, err)
		return
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := a.DB.QueryContext(c, `SELECT e.id,e.action,e.module,e.target_type,e.target_id,e.summary,e.created_at,COALESCE(u.name,'System') FROM audit_events e LEFT JOIN users u ON u.id=e.actor_id WHERE `+filters+` ORDER BY e.created_at DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, action, module, typ, target, summary, actor string
		var at time.Time
		if rows.Scan(&id, &action, &module, &typ, &target, &summary, &at, &actor) != nil {
			continue
		}
		items = append(items, gin.H{"id": id, "action": action, "actionLabel": auditActionLabel(action), "module": module, "targetType": typ, "targetId": target, "summary": summary, "result": "recorded", "actor": actor, "createdAt": at})
	}
	ok(c, gin.H{"items": items, "pagination": gin.H{"page": page, "limit": limit, "totalItems": total, "totalPages": (total + limit - 1) / limit}})
}

func auditResult(action string, after []byte) string {
	var data map[string]any
	_ = json.Unmarshal(after, &data)
	if result, ok := data["result"].(string); ok && result != "" {
		return result
	}
	if strings.HasSuffix(action, "_failed") || strings.HasSuffix(action, ".rejected") {
		return "failed"
	}
	if strings.HasSuffix(action, "_succeeded") || strings.HasSuffix(action, ".created") || strings.HasSuffix(action, ".updated") || strings.HasSuffix(action, ".deleted") || strings.HasSuffix(action, ".changed") || strings.HasSuffix(action, ".approved") {
		return "success"
	}
	return "recorded"
}

func getAudit(c *gin.Context, a *auth.Service, id string) {
	var action, module, typ, target, summary, actor string
	var at time.Time
	var before, after []byte
	err := a.DB.QueryRowContext(c, `SELECT e.action,e.module,e.target_type,e.target_id,e.summary,e.created_at,COALESCE(u.name,'System'),e.before_data,e.after_data FROM audit_events e LEFT JOIN users u ON u.id=e.actor_id WHERE e.id=$1`, id).Scan(&action, &module, &typ, &target, &summary, &at, &actor, &before, &after)
	if err != nil {
		fail(c, 404, "Audit event tidak ditemukan.")
		return
	}
	ok(c, gin.H{"id": id, "action": action, "actionLabel": auditActionLabel(action), "module": module, "targetType": typ, "targetId": target, "summary": auditDisplaySummary(actor, action, typ, target, summary, before, after), "result": auditResult(action, after), "actor": actor, "createdAt": at, "beforeData": json.RawMessage(before), "afterData": json.RawMessage(after)})
}

type wegrowActivity struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	Category             string  `json:"category"`
	Unit                 string  `json:"unit"`
	Description          string  `json:"description"`
	EvidenceRequirements string  `json:"evidenceRequirements"`
	Mode                 string  `json:"mode"`
	ManualFallback       bool    `json:"manualFallback"`
	Active               bool    `json:"active"`
	Rate                 float64 `json:"seedsRate"`
}

func wegrowActivities(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") && !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	activityWhere := "a.active"
	if a.Can(u, "wegrow.configure") && c.Query("activeOnly") != "true" {
		activityWhere = "TRUE"
	}
	rows, err := a.DB.QueryContext(c, `SELECT a.id,a.name,a.category,a.unit,a.description,a.evidence_requirements,a.mode,a.manual_fallback,a.active,COALESCE((SELECT rv.seeds_rate FROM wegrow_rule_versions rv WHERE rv.activity_id=a.id ORDER BY rv.version DESC LIMIT 1),0) FROM wegrow_activities a WHERE `+activityWhere+` ORDER BY a.name`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []wegrowActivity{}
	for rows.Next() {
		var x wegrowActivity
		if rows.Scan(&x.ID, &x.Name, &x.Category, &x.Unit, &x.Description, &x.EvidenceRequirements, &x.Mode, &x.ManualFallback, &x.Active, &x.Rate) == nil {
			items = append(items, x)
		}
	}
	ok(c, items)
}
func isValidWegrowRate(rate float64) bool {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate > 100000 {
		return false
	}
	return math.Abs(rate*2-math.Round(rate*2)) < 1e-9
}

func wegrowCreateActivity(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Name, Category, Unit, Description, EvidenceRequirements, Mode string
		ManualFallback                                                bool    `json:"manualFallback"`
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
	if p.Name == "" || len([]rune(p.Name)) > 90 ||
		p.Unit == "" || len([]rune(p.Unit)) > 55 ||
		p.Description == "" || len([]rune(p.Description)) > 400 ||
		p.EvidenceRequirements == "" || len([]rune(p.EvidenceRequirements)) > 400 ||
		!isValidWegrowRate(p.SeedsRate) ||
		!map[string]bool{"Do More": true, "Be More": true, "Get More": true}[p.Category] ||
		!map[string]bool{"Manual": true, "Automatic": true}[p.Mode] {
		fail(c, 400, "Activity (maks 90 karakter), kategori, satuan, deskripsi/syarat bukti (maks 400 karakter), mode, dan Seeds rate (0–100.000 kelipatan 0,5) wajib valid.")
		return
	}
	if p.Mode != "Automatic" {
		p.ManualFallback = false
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var dup bool
	if err = tx.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM wegrow_activities WHERE lower(trim(name)) = lower(trim($1)))`, p.Name).Scan(&dup); err != nil {
		writeError(c, err)
		return
	}
	if dup {
		fail(c, 409, "Nama activity sudah digunakan.")
		return
	}
	id := ksuid.New().String()
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, p.Name, p.Category, p.Unit, p.Description, p.EvidenceRequirements, p.Mode, p.ManualFallback, u.ID); err != nil {
		fail(c, 409, "Nama activity sudah digunakan.")
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,$3,$4)`, ksuid.New().String(), id, p.SeedsRate, u.ID); err != nil {
		writeError(c, err)
		return
	}
	afterJSON, _ := json.Marshal(map[string]any{
		"name":                 p.Name,
		"category":             p.Category,
		"unit":                 p.Unit,
		"mode":                 p.Mode,
		"manualFallback":       p.ManualFallback,
		"seedsRate":            p.SeedsRate,
		"description":          p.Description,
		"evidenceRequirements": p.EvidenceRequirements,
	})
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,after_data,summary) VALUES($1,$2,'wegrow.activity_created','wegrow','wegrow_activity',$3,$4,$5)`,
		ksuid.New().String(), u.ID, id, afterJSON, fmt.Sprintf("%s menambahkan aktivitas WeGrow %q (%.2f Seeds / %s).", u.Name, p.Name, p.SeedsRate, p.Unit)); err != nil {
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
		Name                 *string  `json:"name"`
		Category             *string  `json:"category"`
		Unit                 *string  `json:"unit"`
		Mode                 *string  `json:"mode"`
		ManualFallback       *bool    `json:"manualFallback"`
		Description          *string  `json:"description"`
		EvidenceRequirements *string  `json:"evidenceRequirements"`
		Active               *bool    `json:"active"`
		SeedsRate            *float64 `json:"seedsRate"`
	}
	if !bind(c, &p) {
		return
	}
	if p.Category != nil {
		v := strings.TrimSpace(*p.Category)
		if !map[string]bool{"Do More": true, "Be More": true, "Get More": true}[v] {
			fail(c, 400, "Kategori harus Do More, Be More, atau Get More.")
			return
		}
		p.Category = &v
	}
	if p.Unit != nil {
		v := strings.TrimSpace(*p.Unit)
		if v == "" || len([]rune(v)) > 55 {
			fail(c, 400, "Unit wajib diisi (maks 55 karakter).")
			return
		}
		p.Unit = &v
	}
	if p.Mode != nil {
		v := strings.TrimSpace(*p.Mode)
		if !map[string]bool{"Manual": true, "Automatic": true}[v] {
			fail(c, 400, "Mode harus Manual atau Automatic.")
			return
		}
		p.Mode = &v
		if v != "Automatic" {
			f := false
			p.ManualFallback = &f
		}
	}
	if p.Description != nil {
		v := strings.TrimSpace(*p.Description)
		if v == "" || len([]rune(v)) > 400 {
			fail(c, 400, "Description wajib diisi (maks 400 karakter).")
			return
		}
		p.Description = &v
	}
	if p.EvidenceRequirements != nil {
		v := strings.TrimSpace(*p.EvidenceRequirements)
		if v == "" || len([]rune(v)) > 400 {
			fail(c, 400, "Evidence requirements wajib diisi (maks 400 karakter).")
			return
		}
		p.EvidenceRequirements = &v
	}
	if p.SeedsRate != nil && !isValidWegrowRate(*p.SeedsRate) {
		fail(c, 400, "Seeds rate harus antara 0 sampai 100.000 dengan kelipatan 0,5.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var prev wegrowActivity
	err = tx.QueryRowContext(c, `SELECT a.id,a.name,a.category,a.unit,a.description,a.evidence_requirements,a.mode,a.manual_fallback,a.active,COALESCE((SELECT rv.seeds_rate FROM wegrow_rule_versions rv WHERE rv.activity_id=a.id ORDER BY rv.version DESC LIMIT 1),0) FROM wegrow_activities a WHERE a.id=$1 FOR UPDATE`, id).
		Scan(&prev.ID, &prev.Name, &prev.Category, &prev.Unit, &prev.Description, &prev.EvidenceRequirements, &prev.Mode, &prev.ManualFallback, &prev.Active, &prev.Rate)
	if err == sql.ErrNoRows {
		fail(c, 404, "Activity tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `UPDATE wegrow_activities SET category=COALESCE($2,category),unit=COALESCE($3,unit),mode=COALESCE($4,mode),manual_fallback=COALESCE($5,manual_fallback),description=COALESCE($6,description),evidence_requirements=COALESCE($7,evidence_requirements),active=COALESCE($8,active),updated_at=now() WHERE id=$1`, id, p.Category, p.Unit, p.Mode, p.ManualFallback, p.Description, p.EvidenceRequirements, p.Active); err != nil {
		writeError(c, err)
		return
	}
	newRate := prev.Rate
	if p.SeedsRate != nil {
		var v int
		if err = tx.QueryRowContext(c, `SELECT COALESCE(MAX(version),0)+1 FROM wegrow_rule_versions WHERE activity_id=$1`, id).Scan(&v); err != nil {
			writeError(c, err)
			return
		}
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,$3,$4,$5)`, ksuid.New().String(), id, v, *p.SeedsRate, u.ID); err != nil {
			writeError(c, err)
			return
		}
		newRate = *p.SeedsRate
	}
	after := prev
	if p.Category != nil {
		after.Category = *p.Category
	}
	if p.Unit != nil {
		after.Unit = *p.Unit
	}
	if p.Mode != nil {
		after.Mode = *p.Mode
	}
	if p.ManualFallback != nil {
		after.ManualFallback = *p.ManualFallback
	}
	if p.Description != nil {
		after.Description = *p.Description
	}
	if p.EvidenceRequirements != nil {
		after.EvidenceRequirements = *p.EvidenceRequirements
	}
	if p.Active != nil {
		after.Active = *p.Active
	}
	after.Rate = newRate
	beforeJSON, _ := json.Marshal(prev)
	afterJSON, _ := json.Marshal(after)
	action := "wegrow.activity_updated"
	summary := fmt.Sprintf("%s memperbarui aktivitas WeGrow %q.", u.Name, prev.Name)
	if p.SeedsRate != nil && *p.SeedsRate != prev.Rate {
		action = "wegrow.rate_updated"
		summary = fmt.Sprintf("%s mengubah rate WeGrow %q dari %.2f menjadi %.2f Seeds/%s.", u.Name, prev.Name, prev.Rate, newRate, after.Unit)
	}
	if _, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,before_data,after_data,summary) VALUES($1,$2,$3,'wegrow','wegrow_activity',$4,$5,$6,$7)`,
		ksuid.New().String(), u.ID, action, id, beforeJSON, afterJSON, summary); err != nil {
		writeError(c, err)
		return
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
	period, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{
		"cutoffDay":  period.CutoffDay,
		"defaultDay": 31,
		"cutoffTime": period.CutoffTime,
		"startDate":  period.StartDate,
		"endDate":    period.EndDate,
		"cutoffAt":   period.CutoffAt,
		"periodKey":  period.Key,
		"status":     period.Status,
		"canSubmit":  period.CanSubmit,
		"message":    period.Message,
		"timezone":   period.Timezone,
	})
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
	review := c.Query("scope") == "review"
	if review && !a.Can(u, "wegrow.read_verification_queue") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if !review && !a.Can(u, "programs.wegrow.read") && !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	where := "s.owner_id=$1"
	orderBy := "s.submitted_at DESC, s.id DESC"
	args := []any{u.ID}
	if review {
		where = "s.owner_id<>$1"
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" && st != "all" {
		args = append(args, st)
		where += fmt.Sprintf(" AND s.status=$%d", len(args))
	}
	if p := strings.TrimSpace(c.Query("period")); p != "" && p != "all" {
		win, winErr := resolveWegrowPeriodWindow(c, a.DB, wegrowNow(a), p)
		if winErr != nil {
			writeError(c, winErr)
			return
		}
		if !win.Start.IsZero() && !win.EndExclusive.IsZero() {
			args = append(args, win.Start, win.EndExclusive)
			where += fmt.Sprintf(" AND s.submitted_at >= $%d AND s.submitted_at < $%d", len(args)-1, len(args))
		}
	}
	rows, err := a.DB.QueryContext(c, `SELECT s.id,s.activity_id,u.name,a.name,a.unit,s.quantity,s.rate_snapshot,s.potential_seeds,COALESCE(c.approved_seeds,0),s.period_key,s.status,s.evidence,s.activity_details,s.note,s.submitted_at,s.updated_at FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id JOIN users u ON u.id=s.owner_id LEFT JOIN wegrow_seed_credits c ON c.submission_id=s.id WHERE `+where+` ORDER BY `+orderBy, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, activityID, ownerName, name, unit, period, status string
		var q, rate, potential, awarded float64
		var evidence []byte
		var details, note string
		var submitted, updated time.Time
		if rows.Scan(&id, &activityID, &ownerName, &name, &unit, &q, &rate, &potential, &awarded, &period, &status, &evidence, &details, &note, &submitted, &updated) == nil {
			var evidenceValue any
			_ = json.Unmarshal(evidence, &evidenceValue)
			items = append(items, gin.H{"id": id, "activityId": activityID, "ownerName": ownerName, "activity": name, "unit": unit, "quantity": q, "rateSnapshot": rate, "potentialSeeds": potential, "awardedSeeds": awarded, "period": period, "status": status, "evidence": evidenceValue, "activityDetails": details, "note": note, "submittedAt": submitted, "updatedAt": updated})
		}
	}
	resp := gin.H{"items": items, "reviewer": review}
	if review {
		var pendingCnt, approvedCnt, rejectedCnt, revisionCnt, actCnt int
		var approvedSeedsTotal float64
		_ = a.DB.QueryRowContext(c, `SELECT
			COUNT(*) FILTER (WHERE status='Pending verification'),
			COUNT(*) FILTER (WHERE status='Approved · Points credited'),
			COUNT(*) FILTER (WHERE status='Rejected'),
			COUNT(*) FILTER (WHERE status='Need Revision')
		FROM wegrow_submissions WHERE owner_id<>$1`, u.ID).Scan(&pendingCnt, &approvedCnt, &rejectedCnt, &revisionCnt)
		_ = a.DB.QueryRowContext(c, `SELECT COALESCE(SUM(c.approved_seeds),0) FROM wegrow_seed_credits c JOIN wegrow_submissions s ON s.id=c.submission_id WHERE s.status='Approved · Points credited'`).Scan(&approvedSeedsTotal)
		_ = a.DB.QueryRowContext(c, `SELECT COUNT(*) FROM wegrow_activities WHERE active`).Scan(&actCnt)
		resp["summary"] = gin.H{
			"pending":              pendingCnt,
			"approved":             approvedCnt,
			"rejected":             rejectedCnt,
			"needRevision":         revisionCnt,
			"approvedSeedsAllTime": approvedSeedsTotal,
			"activityCount":        actCnt,
		}
	}
	ok(c, resp)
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
	var manualFallback bool
	var rate float64
	err := a.DB.QueryRowContext(c, `SELECT a.name,a.mode,a.manual_fallback,rv.seeds_rate FROM wegrow_activities a JOIN LATERAL (SELECT seeds_rate FROM wegrow_rule_versions WHERE activity_id=a.id ORDER BY version DESC LIMIT 1) rv ON true WHERE a.id=$1 AND a.active`, p.ActivityID).Scan(&activity, &mode, &manualFallback, &rate)
	if err != nil {
		fail(c, 400, "Activity tidak ditemukan atau tidak aktif.")
		return
	}
	if mode == "Automatic" && !manualFallback {
		fail(c, 400, "Activity automatic dikreditkan otomatis dan tidak menerima klaim manual.")
		return
	}
	now := wegrowNow(a)
	period, err := loadWegrowPeriod(c, a.DB, now)
	if err != nil {
		writeError(c, err)
		return
	}
	if !period.CanSubmit {
		fail(c, 422, period.Message)
		return
	}
	id := ksuid.New().String()
	potential := math.Round(p.Quantity*rate*100) / 100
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
	_, err = tx.ExecContext(c, `INSERT INTO wegrow_submissions(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,evidence,activity_details,idempotency_key,submitted_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'Pending verification',$9,$10,$11,$12,$12)`, id, p.ActivityID, ruleID, u.ID, p.Quantity, rate, potential, period.Key, evidence, strings.TrimSpace(p.ActivityDetails), p.IdempotencyKey, now)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT $1 || '-' || u.id,u.id,'wegrow_review','Aktivitas WeGrow perlu direview',$2,$4
 FROM users u WHERE u.status='Active' AND u.id<>$3 AND EXISTS (
 SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id
 WHERE ur.user_id=u.id AND p.permission_key='wegrow.verify')`, ksuid.New().String(), u.Name+" mengajukan aktivitas WeGrow \""+activity+"\". Mohon verifikasi bukti yang dilampirkan.", u.ID, "/wegrow/review?submission="+id)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,to_status) VALUES($1,$2,$3,'submitted','Pending verification')`, ksuid.New().String(), id, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.submitted','wegrow','wegrow_submission',$3,$4)`,
		ksuid.New().String(), u.ID, id, fmt.Sprintf("%s mengajukan aktivitas WeGrow %q.", u.Name, activity))
	if err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	wegrowSubmission(c, a, id)
}

func wegrowUploadEvidence(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	period, err := loadWegrowPeriod(c, a.DB, wegrowNow(a))
	if err != nil {
		writeError(c, err)
		return
	}
	if !period.CanSubmit {
		fail(c, 422, period.Message)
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
	var owner, activityID string
	var activity, unit, desc, details, status, note, period string
	var q, rate, potential float64
	var evidence []byte
	var submitted, updated time.Time
	err := a.DB.QueryRowContext(c, `SELECT s.owner_id,s.activity_id,a.name,a.unit,a.description,s.activity_details,s.quantity,s.rate_snapshot,s.potential_seeds,s.status,s.evidence,s.note,s.period_key,s.submitted_at,s.updated_at FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id WHERE s.id=$1`, id).Scan(&owner, &activityID, &activity, &unit, &desc, &details, &q, &rate, &potential, &status, &evidence, &note, &period, &submitted, &updated)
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
	ok(c, gin.H{"id": id, "activityId": activityID, "activity": activity, "unit": unit, "description": desc, "activityDetails": details, "quantity": q, "rateSnapshot": rate, "potentialSeeds": potential, "status": status, "evidence": ev, "note": note, "period": period, "submittedAt": submitted, "updatedAt": updated})
}

func wegrowResubmitSubmission(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	var p struct {
		Quantity        float64          `json:"quantity"`
		ActivityDetails string           `json:"activityDetails"`
		Evidence        []map[string]any `json:"evidence"`
	}
	if !bind(c, &p) {
		return
	}
	details := strings.TrimSpace(p.ActivityDetails)
	if p.Quantity <= 0 || p.Quantity != math.Trunc(p.Quantity) || len([]rune(details)) < 6 || len(p.Evidence) == 0 || len(p.Evidence) > 5 {
		fail(c, 400, "Quantity bulat positif, detail aktivitas (min. 6 karakter), dan 1–5 evidence wajib valid.")
		return
	}
	now := wegrowNow(a)
	period, err := loadWegrowPeriod(c, a.DB, now)
	if err != nil {
		writeError(c, err)
		return
	}
	if !period.CanSubmit {
		fail(c, 422, period.Message)
		return
	}
	evidence, _ := json.Marshal(p.Evidence)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	var owner, status, activityName string
	var rateSnapshot float64
	if err = tx.QueryRowContext(c, `SELECT s.owner_id, s.status, s.rate_snapshot, a.name FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id WHERE s.id=$1 FOR UPDATE`, id).
		Scan(&owner, &status, &rateSnapshot, &activityName); err == sql.ErrNoRows {
		fail(c, 404, "Submission tidak ditemukan.")
		return
	} else if err != nil {
		writeError(c, err)
		return
	}
	if owner != u.ID {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	if status != wegrowStatusNeedRevision {
		fail(c, 409, "Hanya submission berstatus Need Revision yang dapat diedit dan dikirim ulang.")
		return
	}
	potential := math.Round(p.Quantity*rateSnapshot*100) / 100
	if _, err = tx.ExecContext(c, `UPDATE wegrow_submissions SET quantity=$2,potential_seeds=$3,activity_details=$4,evidence=$5::jsonb,status=$6,note='',version=version+1,updated_at=$7 WHERE id=$1`,
		id, p.Quantity, potential, details, string(evidence), wegrowStatusPending, now); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,'resubmitted',$4,$5,$6)`,
		ksuid.New().String(), id, u.ID, wegrowStatusNeedRevision, wegrowStatusPending, "Revisi dikirim ulang oleh karyawan."); err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'wegrow.resubmitted','wegrow','wegrow_submission',$3,$4)`,
		ksuid.New().String(), u.ID, id, fmt.Sprintf("%s mengirim ulang revisi aktivitas WeGrow %q.", u.Name, activityName))
	if _, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
 SELECT $1 || '-' || u.id,u.id,'wegrow_review','Revisi WeGrow perlu direview',$2,$4
 FROM users u WHERE u.status='Active' AND u.id<>$3 AND EXISTS (
 SELECT 1 FROM user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id
 WHERE ur.user_id=u.id AND p.permission_key='wegrow.verify')`, ksuid.New().String(), u.Name+" mengirim ulang revisi aktivitas WeGrow \""+activityName+"\". Mohon verifikasi bukti yang diperbarui.", u.ID, "/wegrow/review?submission="+id); err != nil {
		writeError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	wegrowSubmission(c, a, id)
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
	if owner == u.ID {
		fail(c, 403, "Pemohon tidak dapat memverifikasi pengajuan sendiri.")
		return
	}
	var activityName string
	if err = tx.QueryRowContext(c, `SELECT a.name FROM wegrow_submissions s JOIN wegrow_activities a ON a.id=s.activity_id WHERE s.id=$1`, id).Scan(&activityName); err != nil {
		writeError(c, err)
		return
	}
	if status != wegrowStatusPending && status != wegrowStatusNeedRevision {
		fail(c, 409, "Submission sudah diproses.")
		return
	}
	decisionKey := map[string]string{
		wegrowStatusApproved:     "approved",
		wegrowStatusRejected:     "rejected",
		wegrowStatusNeedRevision: "need_revision",
	}[next]
	if _, err = tx.ExecContext(c, `UPDATE wegrow_submissions SET status=$2,note=$3,version=version+1,updated_at=now() WHERE id=$1`, id, next, note); err != nil {
		writeError(c, err)
		return
	}
	if _, err = tx.ExecContext(c, `INSERT INTO wegrow_events(id,submission_id,actor_id,action,from_status,to_status,note) VALUES($1,$2,$3,$4,$5,$6,$7)`, ksuid.New().String(), id, u.ID, decisionKey, status, next, note); err != nil {
		writeError(c, err)
		return
	}
	if next == wegrowStatusApproved {
		if _, err = tx.ExecContext(c, `INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_by) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, id, owner, potential, potential, u.ID); err != nil {
			writeError(c, err)
			return
		}
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,$3,'wegrow','wegrow_submission',$4,$5)`, ksuid.New().String(), u.ID, "wegrow."+decisionKey, id, auditDisplaySummary(u.Name, "wegrow."+decisionKey, "wegrow_submission", id, activityName, nil, nil))
	if decisionKey != "" {
		title := "WeGrow submission diperbarui"
		if next == wegrowStatusRejected {
			title = "WeGrow submission ditolak"
		} else if next == wegrowStatusNeedRevision {
			title = "WeGrow submission perlu direvisi"
		} else if next == wegrowStatusApproved {
			title = "WeGrow submission disetujui"
		}
		_, err = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES($1,$2,$3,$4,$5,$6)`, ksuid.New().String(), owner, "wegrow_"+decisionKey, title, notificationBody("Aktivitas WeGrow", activityName, next, u.Name, note), "/wegrow?submission="+id)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	wegrowSubmission(c, a, id)
}

func wegrowLeaderboard(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	if !a.Can(u, "programs.wegrow.read") && !a.Can(u, "home.view") && !a.Can(u, "wegrow.configure") {
		fail(c, 403, "Akses tidak diizinkan.")
		return
	}
	period := c.DefaultQuery("period", "active")
	showAll := c.Query("all") == "true"
	tz := wegrowWIB
	now := wegrowNow(a).In(tz)
	activePeriod, err := loadWegrowPeriod(c, a.DB, now)
	if err != nil {
		writeError(c, err)
		return
	}
	var start, endExclusive time.Time
	switch period {
	case "active":
		start = activePeriod.StartAt
		endExclusive = activePeriod.EndExclusive
	case "monthly":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, tz)
	case "quarterly":
		qm := ((now.Month()-1)/3)*3 + 1
		start = time.Date(now.Year(), qm, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(now.Year(), qm+3, 1, 0, 0, 0, 0, tz)
	case "half-yearly":
		m := time.Month(1)
		if now.Month() > 6 {
			m = 7
		}
		start = time.Date(now.Year(), m, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(now.Year(), m+6, 1, 0, 0, 0, 0, tz)
	case "annually":
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, tz)
		endExclusive = time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, tz)
	default:
		period = "all"
	}

	args := []any{}
	dateFilter := ""
	periodStart := ""
	periodEnd := ""
	if !start.IsZero() && !endExclusive.IsZero() {
		dateFilter = " AND s.submitted_at >= $1 AND s.submitted_at < $2"
		args = append(args, start, endExclusive)
		periodStart = start.Format("2006-01-02")
		periodEnd = endExclusive.Add(-time.Second).Format("2006-01-02")
	}
	q := `SELECT u.id, u.name, COALESCE(ed.employee_code, ''), COALESCE(sc.total_seeds, 0)
	FROM users u
	LEFT JOIN employee_directory ed ON ed.linked_user_id = u.id AND ed.deleted_at IS NULL
	LEFT JOIN (
		SELECT c.owner_id, SUM(c.approved_seeds) AS total_seeds
		FROM wegrow_seed_credits c
		JOIN wegrow_submissions s ON s.id = c.submission_id
		LEFT JOIN employee_directory ed2 ON ed2.linked_user_id = c.owner_id AND ed2.deleted_at IS NULL
		WHERE s.status = 'Approved · Points credited'` + dateFilter + `
			AND (ed2.join_date IS NULL OR (s.submitted_at AT TIME ZONE 'Asia/Jakarta')::date >= ed2.join_date)
		GROUP BY c.owner_id
	) sc ON sc.owner_id = u.id
	WHERE u.status = 'Active'
		AND u.system_managed = false
		AND (ed.id IS NULL OR ed.employment_status = 'Active')
		AND NOT EXISTS (SELECT 1 FROM employee_directory ed_del WHERE ed_del.linked_user_id = u.id AND ed_del.deleted_at IS NOT NULL)
	ORDER BY COALESCE(sc.total_seeds, 0) DESC, LOWER(u.name) ASC, u.id ASC`

	rows, err := a.DB.QueryContext(c, q, args...)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()

	allItems := []gin.H{}
	rank := 1
	myRank := 0
	var mySeeds float64
	for rows.Next() {
		var id, name, empCode string
		var seeds float64
		if rows.Scan(&id, &name, &empCode, &seeds) == nil {
			allItems = append(allItems, gin.H{
				"rank":          rank,
				"userId":        id,
				"employeeCode":  empCode,
				"name":          name,
				"approvedSeeds": seeds,
			})
			if id == u.ID {
				myRank = rank
				mySeeds = seeds
			}
			rank++
		}
	}
	items := allItems
	if !showAll && len(items) > 10 {
		items = items[:10]
	}
	ok(c, gin.H{
		"period":       period,
		"periodStart":  periodStart,
		"periodEnd":    periodEnd,
		"timezone":     "Asia/Jakarta",
		"items":        items,
		"myRank":       myRank,
		"mySeeds":      mySeeds,
		"totalGrowers": len(allItems),
		"activePeriod": activePeriod,
	})
}
func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			fail(c, 400, "Field payload tidak dikenal: "+strings.TrimPrefix(err.Error(), "json: unknown field "))
			return false
		}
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
		if u.MustChangePassword {
			if c.Request.URL.Path != "/v1/auth/session" && c.Request.URL.Path != "/v1/auth/change-password" {
				fail(c, 403, "Buat password baru sebelum menggunakan aplikasi.")
				return
			}
			c.Set("currentUser", u)
			c.Next()
			return
		}
		if !a.Can(u, "workspace.access") {
			fail(c, 403, "Akses workspace tidak diizinkan.")
			return
		}
		if err := applyDueEmployeeTransitions(c.Request.Context(), a.DB); err != nil {
			writeError(c, err)
			return
		}
		u, err = a.Verify(c.Request.Context(), raw)
		if err != nil {
			writeError(c, err)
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
