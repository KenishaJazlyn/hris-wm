package routes

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

func TestIsValidWegrowRate(t *testing.T) {
	valid := []float64{0, 0.5, 1, 1.5, 10, 99999.5, 100000}
	for _, r := range valid {
		if !isValidWegrowRate(r) {
			t.Fatalf("expected rate %v to be valid", r)
		}
	}
	invalid := []float64{-0.5, -1, 1.3, 1.25, 100000.5, 100001, math.NaN(), math.Inf(1), math.Inf(-1)}
	for _, r := range invalid {
		if isValidWegrowRate(r) {
			t.Fatalf("expected rate %v to be invalid", r)
		}
	}
}

func TestResolveWegrowPeriod(t *testing.T) {
	baseSchedule := []wegrowPeriodScheduleEntry{
		{ID: "p1", StartMonth: "2026-10", DurationMonths: 3},
	}

	t.Run("active 3-month period open before cutoff", func(t *testing.T) {
		now := time.Date(2026, 12, 18, 10, 0, 0, 0, wegrowWIB)
		p := resolveWegrowPeriod(now, baseSchedule)
		if p.Status != "open" || !p.CanSubmit || !p.Started {
			t.Fatalf("got status=%q canSubmit=%v started=%v, want open/true/true", p.Status, p.CanSubmit, p.Started)
		}
		if p.StartDate != "2026-10-01" || p.EndDate != "2026-12-31" || p.NextStartDate != "2027-01-01" || p.CutoffTime != "23:59:59" {
			t.Fatalf("unexpected period window: %+v", p)
		}
	})

	t.Run("exact cutoff 23:59:59 WIB is still open", func(t *testing.T) {
		now := time.Date(2026, 12, 31, 23, 59, 59, 0, wegrowWIB)
		p := resolveWegrowPeriod(now, baseSchedule)
		if p.Status != "open" || !p.CanSubmit || p.StartDate != "2026-10-01" || p.EndDate != "2026-12-31" {
			t.Fatalf("expected open at 23:59:59 WIB: %+v", p)
		}
	})

	t.Run("rollover at 00:00:00 WIB enters next cycle", func(t *testing.T) {
		now := time.Date(2027, 1, 1, 0, 0, 0, 0, wegrowWIB)
		p := resolveWegrowPeriod(now, baseSchedule)
		if p.Status != "open" || !p.CanSubmit || p.StartDate != "2027-01-01" || p.EndDate != "2027-03-31" {
			t.Fatalf("expected rollover to 2027-01..2027-03: %+v", p)
		}
	})

	t.Run("scheduled duration change applies only on next period", func(t *testing.T) {
		sched := []wegrowPeriodScheduleEntry{
			{ID: "p1", StartMonth: "2026-10", DurationMonths: 3},
			{ID: "p2", StartMonth: "2027-01", DurationMonths: 6},
		}
		dec := resolveWegrowPeriod(time.Date(2026, 12, 15, 12, 0, 0, 0, wegrowWIB), sched)
		if dec.DurationMonths != 3 || dec.EndDate != "2026-12-31" || dec.PendingChange == nil || dec.PendingChange.DurationMonths != 6 {
			t.Fatalf("dec should keep 3-month active and 6-month pending: %+v", dec)
		}
		jan := resolveWegrowPeriod(time.Date(2027, 1, 2, 9, 0, 0, 0, wegrowWIB), sched)
		if jan.DurationMonths != 6 || jan.StartDate != "2027-01-01" || jan.EndDate != "2027-06-30" || jan.PendingChange != nil {
			t.Fatalf("jan should activate 6-month period: %+v", jan)
		}
	})

	t.Run("not started before programStart blocks submit", func(t *testing.T) {
		now := time.Date(2026, 9, 15, 9, 0, 0, 0, wegrowWIB)
		p := resolveWegrowPeriod(now, baseSchedule)
		if p.Status != "not_started" || p.CanSubmit || p.Started {
			t.Fatalf("expected not_started before 2026-10: %+v", p)
		}
	})

	t.Run("february leap and non-leap closing dates", func(t *testing.T) {
		nonLeap := resolveWegrowPeriod(time.Date(2026, 2, 28, 23, 59, 59, 0, wegrowWIB), []wegrowPeriodScheduleEntry{{ID: "f1", StartMonth: "2026-01", DurationMonths: 2}})
		if nonLeap.EndDate != "2026-02-28" || !nonLeap.CanSubmit {
			t.Fatalf("unexpected non-leap feb end: %+v", nonLeap)
		}
		leap := resolveWegrowPeriod(time.Date(2028, 2, 29, 23, 59, 59, 0, wegrowWIB), []wegrowPeriodScheduleEntry{{ID: "f2", StartMonth: "2028-01", DurationMonths: 2}})
		if leap.EndDate != "2028-02-29" || !leap.CanSubmit {
			t.Fatalf("unexpected leap feb end: %+v", leap)
		}
	})
}

// Run against disposable dev DB: HRIS_INTEGRATION_TEST=1 go test ./internal/routes -run TestWeGrowAcceptanceFlow
func TestWeGrowAcceptanceFlow(t *testing.T) {
	if os.Getenv("HRIS_INTEGRATION_TEST") != "1" {
		t.Skip("development DB integration test is opt-in")
	}
	dsn := os.Getenv("DATABASE_URL")
	if !strings.Contains(dsn, "hris_wm_dev") && !strings.Contains(dsn, "hris_wm_test") {
		t.Fatal("refusing non-development database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Ping(); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	currentTime := time.Date(2026, 12, 15, 10, 0, 0, 0, wegrowWIB)
	a := auth.New(db, "integration-secret-is-long-enough-32")
	a.Now = func() time.Time { return currentTime }

	ownerID := ksuid.New().String()
	otherID := ksuid.New().String()
	reviewerID := ksuid.New().String()
	activityID := "wg-test-" + ksuid.New().String()
	autoStrictID := "wg-autostrict-" + ksuid.New().String()
	autoFallbackID := "wg-autofallback-" + ksuid.New().String()

	// Snapshot existing period schedules so cleanup restores exact state.
	origSched := []wegrowPeriodScheduleEntry{}
	if rows, qErr := db.Query(`SELECT id, start_month, duration_months FROM wegrow_period_schedules ORDER BY start_month ASC`); qErr == nil {
		for rows.Next() {
			var e wegrowPeriodScheduleEntry
			if rows.Scan(&e.ID, &e.StartMonth, &e.DurationMonths) == nil {
				origSched = append(origSched, e)
			}
		}
		rows.Close()
	}

	for _, u := range []struct{ id, name string }{{ownerID, "WG Owner"}, {otherID, "WG Other"}, {reviewerID, "WG HR"}} {
		if _, err = db.Exec(`INSERT INTO users(id,name,email,status) VALUES($1,$2,$3,'Active')`, u.id, u.name, u.id+"@integration.test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by) VALUES($1,$2,'Do More','km','Test manual decimal','Upload Strava screenshot','Manual',false,$3)`, activityID, "Test Manual "+activityID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,1.5,$3)`, ksuid.New().String(), activityID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by) VALUES($1,$2,'Do More','6-day streak','Strict auto','Attendance only','Automatic',false,$3)`, autoStrictID, "Test AutoStrict "+autoStrictID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,10,$3)`, ksuid.New().String(), autoStrictID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by) VALUES($1,$2,'Be More','week','Auto with fallback','Upload weekly drill screenshot','Automatic',true,$3)`, autoFallbackID, "Test AutoFallback "+autoFallbackID, reviewerID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,5,$3)`, ksuid.New().String(), autoFallbackID, reviewerID); err != nil {
		t.Fatal(err)
	}

	_, _ = db.Exec(`DELETE FROM wegrow_period_schedules`)
	_, _ = db.Exec(`INSERT INTO wegrow_period_schedules(id,start_month,duration_months,created_by) VALUES('wg-test-sched','2026-10',3,$1)`, reviewerID)

	t.Cleanup(func() {
		db.Exec(`DELETE FROM notifications WHERE user_id IN ($1,$2,$3)`, ownerID, otherID, reviewerID)
		db.Exec(`DELETE FROM audit_events WHERE actor_id IN ($1,$2,$3)`, ownerID, otherID, reviewerID)
		db.Exec(`DELETE FROM wegrow_seed_credits WHERE owner_id IN ($1,$2,$3)`, ownerID, otherID, reviewerID)
		db.Exec(`DELETE FROM wegrow_events WHERE submission_id IN (SELECT id FROM wegrow_submissions WHERE owner_id IN ($1,$2,$3))`, ownerID, otherID, reviewerID)
		db.Exec(`DELETE FROM wegrow_submissions WHERE owner_id IN ($1,$2,$3)`, ownerID, otherID, reviewerID)
		db.Exec(`DELETE FROM wegrow_rule_versions WHERE activity_id IN ($1,$2,$3)`, activityID, autoStrictID, autoFallbackID)
		db.Exec(`DELETE FROM wegrow_activities WHERE id IN ($1,$2,$3)`, activityID, autoStrictID, autoFallbackID)
		db.Exec(`DELETE FROM wegrow_period_schedules`)
		for _, s := range origSched {
			db.Exec(`INSERT INTO wegrow_period_schedules(id,start_month,duration_months) VALUES($1,$2,$3)`, s.ID, s.StartMonth, s.DurationMonths)
		}
		db.Exec(`DELETE FROM users WHERE id IN ($1,$2,$3)`, ownerID, otherID, reviewerID)
	})

	owner := auth.User{ID: ownerID, Name: "WG Owner", Status: "Active", Permissions: []string{"workspace.access", "home.view", "programs.wegrow.read"}}
	other := auth.User{ID: otherID, Name: "WG Other", Status: "Active", Permissions: []string{"workspace.access", "home.view", "programs.wegrow.read"}}
	reviewer := auth.User{ID: reviewerID, Name: "WG HR", Status: "Active", Permissions: []string{"workspace.access", "home.view", "programs.wegrow.read", "wegrow.configure", "wegrow.read_verification_queue", "wegrow.verify"}}

	runReq := func(u auth.User, method, target string, payload any, handler func(*gin.Context)) *httptest.ResponseRecorder {
		var body bytes.Buffer
		if payload != nil {
			_ = json.NewEncoder(&body).Encode(payload)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, target, &body)
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("currentUser", u)
		handler(c)
		return w
	}

	// 1. Strict automatic (no manual fallback) blocked with 400.
	wStrict := runReq(owner, http.MethodPost, "/v1/wegrow/submissions", map[string]any{
		"activityId": autoStrictID, "quantity": 1, "activityDetails": "Attempt strict auto",
		"idempotencyKey": ksuid.New().String(), "evidence": []map[string]any{{"name": "a.png"}},
	}, func(c *gin.Context) { wegrowCreateSubmission(c, a) })
	if wStrict.Code != http.StatusBadRequest {
		t.Fatalf("strict auto manual claim: got %d, want 400", wStrict.Code)
	}

	// 2. Automatic with manualFallback=true succeeds!
	wFallback := runReq(owner, http.MethodPost, "/v1/wegrow/submissions", map[string]any{
		"activityId": autoFallbackID, "quantity": 1, "activityDetails": "Weekly Daily Drill proof",
		"idempotencyKey": ksuid.New().String(), "evidence": []map[string]any{{"name": "drill.png"}},
	}, func(c *gin.Context) { wegrowCreateSubmission(c, a) })
	if wFallback.Code != http.StatusOK {
		t.Fatalf("auto fallback manual claim: got %d %s, want 200", wFallback.Code, wFallback.Body.String())
	}

	// 3. Manual decimal rate (3 * 1.5 = 4.5 Seeds).
	submit := func(actID string, qty float64) string {
		res := runReq(owner, http.MethodPost, "/v1/wegrow/submissions", map[string]any{
			"activityId": actID, "quantity": qty, "activityDetails": "Strava run 3 km proof",
			"idempotencyKey": ksuid.New().String(), "evidence": []map[string]any{{"name": "proof.png"}},
		}, func(c *gin.Context) { wegrowCreateSubmission(c, a) })
		if res.Code != http.StatusOK {
			t.Fatalf("submit failed: %d %s", res.Code, res.Body.String())
		}
		var body struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &body)
		return body.Data.ID
	}

	subApprove := submit(activityID, 3) // 4.5 Seeds
	subReject := submit(activityID, 2)  // 3 Seeds
	subRevise := submit(activityID, 2)  // 3 Seeds

	getSummary := func(u auth.User) wegrowSummaryResponse {
		res := runReq(u, http.MethodGet, "/v1/wegrow/summary", nil, func(c *gin.Context) { wegrowSummary(c, a) })
		if res.Code != http.StatusOK {
			t.Fatalf("summary failed: %d %s", res.Code, res.Body.String())
		}
		var out struct {
			Data wegrowSummaryResponse `json:"data"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return out.Data
	}

	// 4. Access isolation: other employee cannot view owner's private submission or review queue.
	if w := runReq(other, http.MethodGet, "/v1/wegrow/submissions/"+subApprove, nil, func(c *gin.Context) { wegrowSubmission(c, a, subApprove) }); w.Code != http.StatusForbidden {
		t.Fatalf("other employee accessing private submission: got %d, want 403", w.Code)
	}
	if w := runReq(other, http.MethodGet, "/v1/wegrow/submissions?scope=review", nil, func(c *gin.Context) { wegrowSubmissions(c, a) }); w.Code != http.StatusForbidden {
		t.Fatalf("other employee accessing review queue: got %d, want 403", w.Code)
	}

	// 5. Reject & Need Revision do not add Seeds; Approve adds 4.5 Seeds.
	runReq(reviewer, http.MethodPost, "/v1/wegrow/submissions/"+subReject+"/reject", map[string]any{"note": "Tidak valid"}, func(c *gin.Context) { wegrowDecision(c, a, subReject, wegrowStatusRejected) })
	runReq(reviewer, http.MethodPost, "/v1/wegrow/submissions/"+subRevise+"/request-revision", map[string]any{"note": "Lengkapi"}, func(c *gin.Context) { wegrowDecision(c, a, subRevise, wegrowStatusNeedRevision) })
	if s := getSummary(owner); s.ActiveSeeds != 0 || s.TotalSeeds != 0 {
		t.Fatalf("rejected/revision should not add seeds: %+v", s)
	}

	wApp := runReq(reviewer, http.MethodPost, "/v1/wegrow/submissions/"+subApprove+"/approve", nil, func(c *gin.Context) { wegrowDecision(c, a, subApprove, wegrowStatusApproved) })
	if wApp.Code != http.StatusOK {
		t.Fatalf("approve failed: %d", wApp.Code)
	}
	if s := getSummary(owner); s.ActiveSeeds != 4.5 || s.TotalSeeds != 4.5 {
		t.Fatalf("after approve want Active=4.5 Total=4.5, got %+v", s)
	}

	// 6. Rate update (1.5 -> 5) preserves historical 4.5 Seeds.
	wRate := runReq(reviewer, http.MethodPatch, "/v1/wegrow/activities/"+activityID, map[string]any{"seedsRate": 5.0}, func(c *gin.Context) { wegrowUpdateActivity(c, a, activityID) })
	if wRate.Code != http.StatusOK {
		t.Fatalf("rate update failed: %d %s", wRate.Code, wRate.Body.String())
	}
	if s := getSummary(owner); s.ActiveSeeds != 4.5 || s.TotalSeeds != 4.5 {
		t.Fatalf("rate change altered historical points: %+v", s)
	}

	// 7. Schedule 6-month duration for next period (2027-01): Dec stays 3-month active.
	wSched := runReq(reviewer, http.MethodPut, "/v1/wegrow/period", map[string]any{"durationMonths": 6}, func(c *gin.Context) { wegrowUpdatePeriod(c, a) })
	if wSched.Code != http.StatusOK {
		t.Fatalf("period schedule failed: %d %s", wSched.Code, wSched.Body.String())
	}
	if s := getSummary(owner); s.Period.DurationMonths != 3 || s.Period.PendingChange == nil || s.Period.PendingChange.DurationMonths != 6 {
		t.Fatalf("expected scheduled 6-month change pending: %+v", s.Period)
	}

	// 8. Period rollover to Jan 2027: Active resets to 0, Total remains 4.5, new 6-month period active!
	currentTime = time.Date(2027, 1, 5, 9, 0, 0, 0, wegrowWIB)
	sNext := getSummary(owner)
	if sNext.ActiveSeeds != 0 || sNext.TotalSeeds != 4.5 || sNext.Period.DurationMonths != 6 || sNext.Period.EndDate != "2027-06-30" {
		t.Fatalf("period rollover mismatch: %+v", sNext)
	}

	// 9. Program not started (Sept 2026) blocks submit with 422.
	currentTime = time.Date(2026, 9, 10, 9, 0, 0, 0, wegrowWIB)
	wBefore := runReq(owner, http.MethodPost, "/v1/wegrow/submissions", map[string]any{
		"activityId": activityID, "quantity": 1, "activityDetails": "Too early",
		"idempotencyKey": ksuid.New().String(), "evidence": []map[string]any{{"name": "early.png"}},
	}, func(c *gin.Context) { wegrowCreateSubmission(c, a) })
	if wBefore.Code != http.StatusUnprocessableEntity {
		t.Fatalf("before program start submit: got %d, want 422", wBefore.Code)
	}
}
