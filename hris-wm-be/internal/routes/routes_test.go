package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"hris-wm-be/internal/auth"
)

func TestProtectedRoutesRejectMissingAndMalformedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := New(auth.New(nil, "unit-test-secret-that-is-long-enough-32"), nil)
	for _, token := range []string{"", "Bearer invalid"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/home", nil)
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("token %q: got %d, want 401", token, w.Code)
		}
	}
}

func TestLoginRejectsMalformedPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := New(auth.New(nil, "unit-test-secret-that-is-long-enough-32"), nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", w.Code)
	}
}
