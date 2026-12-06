package routes

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

// Run only against the disposable development database: HRIS_INTEGRATION_TEST=1 go test ./internal/routes -run TestPeopleCaseDatabaseFlow.
func TestPeopleCaseDatabaseFlow(t *testing.T) {
	if os.Getenv("HRIS_INTEGRATION_TEST") != "1" {
		t.Skip("development DB integration test is opt-in")
	}
	dsn := os.Getenv("DATABASE_URL")
	if !strings.Contains(dsn, "hris_wm_dev") && !strings.Contains(dsn, "hris_wm_test") {
		t.Fatal("refusing non-development database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(); e != nil {
		t.Fatal(e)
	}
	a := auth.New(db, "integration-secret-is-long-enough-32")
	ownerID, reviewerID := ksuid.New().String(), ksuid.New().String()
	for _, x := range []struct{ id, name string }{{ownerID, "Owner"}, {reviewerID, "Reviewer"}} {
		_, e = db.Exec(`INSERT INTO users(id,name,email,status) VALUES($1,$2,$3,'Active')`, x.id, x.name, x.id+"@integration.test")
		if e != nil {
			t.Fatal(e)
		}
	}
	ids := []string{}
	t.Cleanup(func() {
		for _, id := range ids {
			db.Exec(`DELETE FROM notifications WHERE target_path LIKE $1`, "%"+id)
			db.Exec(`DELETE FROM referral_incentive_events WHERE case_id=$1`, id)
			db.Exec(`DELETE FROM referral_incentives WHERE case_id=$1`, id)
			db.Exec(`DELETE FROM people_case_files WHERE case_id=$1`, id)
			db.Exec(`DELETE FROM people_case_events WHERE case_id=$1`, id)
			db.Exec(`DELETE FROM people_cases WHERE id=$1`, id)
		}
		db.Exec(`DELETE FROM users WHERE id IN ($1,$2)`, ownerID, reviewerID)
	})
	owner := auth.User{ID: ownerID, Name: "Owner", Permissions: []string{"loan.create", "loan.read_own", "loan.review", "legal.create", "legal.read_own", "legal.review", "referral.create", "referral.read_own", "referral.review"}}
	reviewer := auth.User{ID: reviewerID, Name: "Reviewer", Permissions: []string{"loan.read_queue", "loan.review", "legal.read_queue", "legal.review", "referral.read_queue", "referral.review"}}
	other := auth.User{ID: "other", Permissions: owner.Permissions}
	cases := []struct {
		kind    string
		details map[string]any
		file    bool
	}{
		{"loan", map[string]any{"name": "Owner", "nik": "1234567890123456", "position": "Staff", "division": "HR", "hireDate": "2020-01-01", "purpose": "Keluarga", "paymentPlan": "Potong Gaji Bulanan", "monthlySalary": 5000000, "amount": 10000000, "tenor": 12, "consent": true}, false},
		{"legal", map[string]any{"name": "Owner", "whatsapp": "081234567890", "division": "HR", "email": "owner@example.test", "subject": "Kontrak", "requestType": "Review Kontrak", "description": "Mohon review kontrak", "urgency": "High"}, false},
		{"referral", map[string]any{"candidateName": "Candidate", "position": "Engineer", "contact": "081234567890"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			body := new(bytes.Buffer)
			w := multipart.NewWriter(body)
			raw, _ := json.Marshal(tc.details)
			w.WriteField("details", string(raw))
			w.WriteField("idempotencyKey", ksuid.New().String())
			if tc.file {
				f, _ := w.CreateFormFile("files_cv", "cv.pdf")
				f.Write([]byte("%PDF-1.4\n1 0 obj\nendobj\n%%EOF"))
			}
			w.Close()
			c, response := testCaseContext(http.MethodPost, "/", body.Bytes(), w.FormDataContentType(), owner)
			createCase(c, a, tc.kind)
			if response.Code != 200 {
				t.Fatalf("create %d: %s", response.Code, response.Body.String())
			}
			var result struct {
				Data struct {
					Request peopleCase `json:"request"`
				} `json:"data"`
			}
			if e = json.Unmarshal(response.Body.Bytes(), &result); e != nil {
				t.Fatal(e)
			}
			id := result.Data.Request.ID
			if id == "" {
				t.Fatal("missing ID")
			}
			ids = append(ids, id)
			c, response = testCaseContext(http.MethodGet, "/", nil, "", other)
			caseDetail(c, a, id)
			if response.Code != 403 {
				t.Fatalf("other employee detail: %d", response.Code)
			}
			c, response = testCaseContext(http.MethodGet, "/", nil, "", reviewer)
			caseDetail(c, a, id)
			if response.Code != 200 {
				t.Fatalf("reviewer detail: %d", response.Code)
			}
			if tc.file {
				var detail struct {
					Data struct {
						Files []struct {
							ID string `json:"id"`
						} `json:"files"`
					} `json:"data"`
				}
				if e = json.Unmarshal(response.Body.Bytes(), &detail); e != nil || len(detail.Data.Files) != 1 {
					t.Fatalf("CV metadata missing: %v", e)
				}
				fileID := detail.Data.Files[0].ID
				c, response = testCaseContext(http.MethodGet, "/", nil, "", other)
				caseFile(c, a, id, fileID)
				if response.Code != 403 {
					t.Fatalf("other employee CV: %d", response.Code)
				}
				c, response = testCaseContext(http.MethodGet, "/", nil, "", owner)
				caseFile(c, a, id, fileID)
				if response.Code != 200 || !strings.HasPrefix(response.Body.String(), "%PDF-") {
					t.Fatalf("owner CV download: %d", response.Code)
				}
			}
			action := "start-review"
			if tc.kind == "referral" {
				action = "screened"
			}
			c, response = testCaseContext(http.MethodPost, "/", []byte(`{"version":1,"note":"Self review"}`), "application/json", owner)
			caseAction(c, a, id, action)
			if response.Code != 403 {
				t.Fatalf("self review should be forbidden: %d %s", response.Code, response.Body.String())
			}
			c, response = testCaseContext(http.MethodPost, "/", []byte(`{"version":1,"note":"Reviewed"}`), "application/json", reviewer)
			caseAction(c, a, id, action)
			if response.Code != 200 {
				t.Fatalf("start review: %d %s", response.Code, response.Body.String())
			}
			c, response = testCaseContext(http.MethodPost, "/", []byte(`{"version":1,"note":"stale"}`), "application/json", reviewer)
			caseAction(c, a, id, action)
			if response.Code != 409 {
				t.Fatalf("stale transition: %d", response.Code)
			}
		})
	}
}
func testCaseContext(method, path string, body []byte, contentType string, u auth.User) (*gin.Context, *httptest.ResponseRecorder) {
	r := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(r)
	c.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
	if contentType != "" {
		c.Request.Header.Set("Content-Type", contentType)
	}
	c.Set("currentUser", u)
	return c, r
}
