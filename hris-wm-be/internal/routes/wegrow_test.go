package routes

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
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
	"hris-wm-be/internal/dbconfig"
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
	t.Cleanup(func() { _ = db.Close() })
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


func TestResolveWegrowPeriodWindow(t *testing.T) {
	now := time.Date(2026, 11, 18, 14, 30, 0, 0, wegrowWIB)
	cases := []struct {
		period    string
		wantStart string
		wantEnd   string
	}{
		{"monthly", "2026-11-01", "2026-11-30"},
		{"quarterly", "2026-10-01", "2026-12-31"},
		{"half-yearly", "2026-07-01", "2026-12-31"},
		{"annually", "2026-01-01", "2026-12-31"},
		{"all", "", ""},
	}
	for _, tc := range cases {
		win, err := resolveWegrowPeriodWindow(context.Background(), nil, now, tc.period)
		if err != nil {
			t.Fatalf("period %s returned error: %v", tc.period, err)
		}
		if win.StartDate != tc.wantStart || win.EndDate != tc.wantEnd {
			t.Fatalf("period %s: got %s..%s, want %s..%s", tc.period, win.StartDate, win.EndDate, tc.wantStart, tc.wantEnd)
		}
	}
}

func TestWeGrowReportAndExportFlow(t *testing.T) {
	if os.Getenv("HRIS_INTEGRATION_TEST") != "1" {
		t.Skip("development DB integration test is opt-in")
	}
	dsn, dsnErr := dbconfig.DSN()
	if dsnErr != nil {
		dsn = os.Getenv("DATABASE_URL")
	}
	if !strings.Contains(dsn, "hris_wm_dev") && !strings.Contains(dsn, "hris_wm_test") && !strings.Contains(dsn, "wmcenter_hris_dev") {
		t.Fatal("refusing non-development database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = db.Ping(); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	currentTime := time.Date(2026, 12, 15, 10, 0, 0, 0, wegrowWIB)
	a := auth.New(db, "integration-secret-is-long-enough-32")
	a.Now = func() time.Time { return currentTime }

	empActiveID := ksuid.New().String()
	empInactiveID := ksuid.New().String()
	hrID := ksuid.New().String()
	activityID := "wg-rep-" + ksuid.New().String()
	rv1ID := ksuid.New().String()
	rv2ID := ksuid.New().String()
	edActiveID := "ed-act-" + ksuid.New().String()
	edInactiveID := "ed-inact-" + ksuid.New().String()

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

	t.Cleanup(func() {
		stmts := []struct {
			q    string
			args []any
		}{
			{`DELETE FROM audit_events WHERE actor_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR actor_id IN ($1,$2,$3)`, []any{empActiveID, empInactiveID, hrID}},
			{`DELETE FROM wegrow_seed_credits WHERE owner_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR credited_by IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR owner_id IN ($1,$2,$3)`, []any{empActiveID, empInactiveID, hrID}},
			{`DELETE FROM wegrow_events WHERE actor_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR submission_id IN (SELECT id FROM wegrow_submissions WHERE owner_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR owner_id IN ($1,$2,$3))`, []any{empActiveID, empInactiveID, hrID}},
			{`DELETE FROM wegrow_submissions WHERE owner_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR owner_id IN ($1,$2,$3)`, []any{empActiveID, empInactiveID, hrID}},
			{`DELETE FROM wegrow_rule_versions WHERE created_by IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR activity_id=$1`, []any{activityID}},
			{`DELETE FROM wegrow_activities WHERE created_by IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR id=$1`, []any{activityID}},
			{`DELETE FROM wegrow_period_schedules`, nil},
			{`DELETE FROM employee_directory WHERE email LIKE '%@integration.test' OR linked_user_id IN (SELECT id FROM users WHERE email LIKE '%@integration.test') OR id IN ($1,$2)`, []any{edActiveID, edInactiveID}},
			{`DELETE FROM users WHERE email LIKE '%@integration.test' OR id IN ($1,$2,$3)`, []any{empActiveID, empInactiveID, hrID}},
		}
		for _, s := range stmts {
			if _, delErr := db.Exec(s.q, s.args...); delErr != nil {
				t.Logf("cleanup error (%s): %v", s.q, delErr)
			}
		}
		for _, e := range origSched {
			db.Exec(`INSERT INTO wegrow_period_schedules(id,start_month,duration_months,created_by) VALUES($1,$2,$3,$4)`, e.ID, e.StartMonth, e.DurationMonths, "usr_admin")
		}
	})

	if _, err = db.Exec(`INSERT INTO users(id,name,email,status) VALUES($1,$2,$3,'Active')`, empActiveID, `=CMD("calc")`, empActiveID+"@integration.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,name,email,status) VALUES($1,$2,$3,'Inactive')`, empInactiveID, "Inactive Historical Grower", empInactiveID+"@integration.test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,name,email,status) VALUES($1,$2,$3,'Active')`, hrID, "HR Export Officer", hrID+"@integration.test"); err != nil {
		t.Fatal(err)
	}

	// Link employee_directory records (including branch transfer / inactive status).
	var branchID string
	_ = db.QueryRow(`SELECT id FROM branches LIMIT 1`).Scan(&branchID)
	if _, err = db.Exec(`INSERT INTO employee_directory(id,employee_code,full_name,email,department,branch_id,position,employment_type,employment_status,join_date,linked_user_id) VALUES($1,$2,$3,$4,'Operations',NULLIF($5,''),'Staff','Permanent','Active','2026-01-01',$6)`,
		edActiveID, "EMP-ACT-"+empActiveID[:6], `=CMD("calc")`, empActiveID+"@integration.test", branchID, empActiveID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO employee_directory(id,employee_code,full_name,email,department,branch_id,position,employment_type,employment_status,join_date,linked_user_id) VALUES($1,$2,$3,$4,'People',NULLIF($5,''),'Staff','Permanent','Inactive','2026-01-01',$6)`,
		edInactiveID, "EMP-INACT-"+empInactiveID[:6], "Inactive Historical Grower", empInactiveID+"@integration.test", branchID, empInactiveID); err != nil {
		t.Fatal(err)
	}

	if _, err = db.Exec(`INSERT INTO wegrow_activities(id,name,category,unit,description,evidence_requirements,mode,manual_fallback,created_by) VALUES($1,$2,'Do More','km','Report test','Upload proof','Manual',false,$3)`, activityID, "Report Activity "+activityID, hrID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,1,1.5,$3)`, rv1ID, activityID, hrID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO wegrow_rule_versions(id,activity_id,version,seeds_rate,created_by) VALUES($1,$2,2,3.0,$3)`, rv2ID, activityID, hrID); err != nil {
		t.Fatal(err)
	}

	_, _ = db.Exec(`DELETE FROM wegrow_period_schedules`)
	_, _ = db.Exec(`INSERT INTO wegrow_period_schedules(id,start_month,duration_months,created_by) VALUES('wg-rep-sched','2026-10',3,$1)`, hrID)

	// Seed submissions:
	// 1. empActiveID in active period (2026-11-10) at rate 1.5, qty 10 => 15.0 Approved
	// 2. empActiveID in active period (2026-12-10) after rate change to 3.0, qty 5 => 15.0 Approved
	// 3. empActiveID Pending & Rejected submissions (must NOT count in Approved Seeds)
	// 4. empInactiveID in past period (2026-08-15) at rate 1.5, qty 4 => 6.0 Approved
	subAct1 := ksuid.New().String()
	subAct2 := ksuid.New().String()
	subPend := ksuid.New().String()
	subRej := ksuid.New().String()
	subHist := ksuid.New().String()

	insertSub := func(id, rvID, owner string, qty, rate, pot float64, periodKey, status, details string, submittedAt time.Time) {
		if _, err := db.Exec(`INSERT INTO wegrow_submissions(id,activity_id,rule_version_id,owner_id,quantity,rate_snapshot,potential_seeds,period_key,status,activity_details,evidence,note,idempotency_key,submitted_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'[{"name":"secret_proof.png","size":1024}]','private reviewer note',$11,$12,$12)`,
			id, activityID, rvID, owner, qty, rate, pot, periodKey, status, details, "key-"+id, submittedAt); err != nil {
			t.Fatal(err)
		}
	}
	insertSub(subAct1, rv1ID, empActiveID, 10, 1.5, 15, "2026-11", wegrowStatusApproved, "private active detail 1", time.Date(2026, 11, 10, 9, 0, 0, 0, wegrowWIB))
	insertSub(subAct2, rv2ID, empActiveID, 5, 3.0, 15, "2026-12", wegrowStatusApproved, "private active detail 2", time.Date(2026, 12, 10, 9, 0, 0, 0, wegrowWIB))
	insertSub(subPend, rv2ID, empActiveID, 20, 3.0, 60, "2026-12", wegrowStatusPending, "private pending detail", time.Date(2026, 12, 11, 9, 0, 0, 0, wegrowWIB))
	insertSub(subRej, rv2ID, empActiveID, 10, 3.0, 30, "2026-12", wegrowStatusRejected, "private rejected detail", time.Date(2026, 12, 12, 9, 0, 0, 0, wegrowWIB))
	insertSub(subHist, rv1ID, empInactiveID, 4, 1.5, 6, "2026-08", wegrowStatusApproved, "private historical detail", time.Date(2026, 8, 15, 9, 0, 0, 0, wegrowWIB))

	for _, cr := range []struct {
		subID, owner string
		seeds        float64
	}{
		{subAct1, empActiveID, 15},
		{subAct2, empActiveID, 15},
		{subHist, empInactiveID, 6},
	} {
		if _, err := db.Exec(`INSERT INTO wegrow_seed_credits(submission_id,owner_id,seeds,approved_seeds,credited_by) VALUES($1,$2,$3,$3,$4)`,
			cr.subID, cr.owner, cr.seeds, hrID); err != nil {
			t.Fatal(err)
		}
	}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		uid := c.GetHeader("X-Test-User")
		var perms []string
		switch uid {
		case hrID:
			perms = []string{"wegrow.read_verification_queue", "wegrow.verify", "wegrow.export"}
		case empActiveID:
			perms = []string{"programs.wegrow.read"}
		}
		c.Set("currentUser", auth.User{ID: uid, Name: "Test Actor", Permissions: perms})
		c.Next()
	})
	r.GET("/v1/wegrow/report", func(c *gin.Context) { wegrowReport(c, a) })
	r.GET("/v1/wegrow/export", func(c *gin.Context) { wegrowExport(c, a) })

	// 1. Unauthorized employee must receive 403 on report and export.
	for _, ep := range []string{"/v1/wegrow/report", "/v1/wegrow/export"} {
		req, _ := http.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("X-Test-User", empActiveID)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("employee %s: got %d, want 403", ep, w.Code)
		}
	}

	// 2. HR report on active period distinguishes period vs all-time totals and preserves historical inactive employee.
	reqRep, _ := http.NewRequest(http.MethodGet, "/v1/wegrow/report?period=active&q=EMP-ACT-"+empActiveID[:6], nil)
	reqRep.Header.Set("X-Test-User", hrID)
	wRep := httptest.NewRecorder()
	r.ServeHTTP(wRep, reqRep)
	if wRep.Code != http.StatusOK {
		t.Fatalf("report active status=%d body=%s", wRep.Code, wRep.Body.String())
	}
	var repEnv struct {
		OK   bool `json:"ok"`
		Data struct {
			PeriodTotals struct {
				ApprovedSeeds float64 `json:"approvedSeeds"`
			} `json:"periodTotals"`
			AllTimeTotals struct {
				ApprovedSeeds float64 `json:"approvedSeeds"`
			} `json:"allTimeTotals"`
			Items []wegrowReportRow `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wRep.Body.Bytes(), &repEnv); err != nil {
		t.Fatal(err)
	}
	if len(repEnv.Data.Items) != 1 || repEnv.Data.Items[0].PeriodApprovedSeeds != 30 || repEnv.Data.Items[0].ApprovedSubmissions != 2 {
		t.Fatalf("unexpected active employee row: %+v", repEnv.Data.Items)
	}
	if repEnv.Data.AllTimeTotals.ApprovedSeeds < 36 || repEnv.Data.AllTimeTotals.ApprovedSeeds <= repEnv.Data.PeriodTotals.ApprovedSeeds {
		t.Fatalf("expected allTimeTotals (%v) > periodTotals (%v) due to historical inactive grower", repEnv.Data.AllTimeTotals.ApprovedSeeds, repEnv.Data.PeriodTotals.ApprovedSeeds)
	}

	// 3. CSV export escapes formulas, strips BOM, omits private evidence/payroll, and writes audit log.
	reqExp, _ := http.NewRequest(http.MethodGet, "/v1/wegrow/export?period=active&q=EMP-ACT-"+empActiveID[:6], nil)
	reqExp.Header.Set("X-Test-User", hrID)
	wExp := httptest.NewRecorder()
	r.ServeHTTP(wExp, reqExp)
	if wExp.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", wExp.Code, wExp.Body.String())
	}
	if wExp.Header().Get("X-Export-Rows") != "1" {
		t.Fatalf("X-Export-Rows = %q, want 1", wExp.Header().Get("X-Export-Rows"))
	}
	rawCSV := wExp.Body.Bytes()
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing UTF-8 BOM")
	}
	csvText := string(bytes.TrimPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}))
	for _, forbidden := range []string{"secret_proof.png", "private active detail", "private reviewer note", "salary", "payroll", "reward"} {
		if strings.Contains(strings.ToLower(csvText), strings.ToLower(forbidden)) {
			t.Fatalf("CSV leaked forbidden content %q", forbidden)
		}
	}
	recs, err := csv.NewReader(strings.NewReader(csvText)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 || recs[1][2] != `'=CMD("calc")` || recs[1][6] != "30.00" {
		t.Fatalf("unexpected CSV records: %+v", recs)
	}

	var auditSummary string
	if err := db.QueryRow(`SELECT summary FROM audit_events WHERE actor_id=$1 AND action='wegrow.export_succeeded' ORDER BY created_at DESC LIMIT 1`, hrID).Scan(&auditSummary); err != nil {
		t.Fatalf("missing export audit event: %v", err)
	}
	if !strings.Contains(auditSummary, "rows=1") {
		t.Fatalf("audit summary missing row count: %q", auditSummary)
	}

	// 4. Empty export returns header-only CSV with X-Export-Rows: 0.
	reqEmpty, _ := http.NewRequest(http.MethodGet, "/v1/wegrow/export?period=active&q=NO_SUCH_EMPLOYEE_XYZ", nil)
	reqEmpty.Header.Set("X-Test-User", hrID)
	wEmpty := httptest.NewRecorder()
	r.ServeHTTP(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusOK || wEmpty.Header().Get("X-Export-Rows") != "0" {
		t.Fatalf("empty export status=%d rows=%s", wEmpty.Code, wEmpty.Header().Get("X-Export-Rows"))
	}
}
