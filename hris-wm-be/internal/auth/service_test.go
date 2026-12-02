package auth

import (
	"database/sql"
	"testing"
	"time"
)

func TestSignedTokenSeparatesAccessAndRefresh(t *testing.T) {
	s := New(&sql.DB{}, "unit-test-secret-that-is-long-enough-32")
	s.Now = time.Now
	access, accessJTI, err := s.token("user-1", "session-1", "access", AccessTTL)
	if err != nil {
		t.Fatal(err)
	}
	refresh, refreshJTI, err := s.token("user-1", "session-1", "refresh", RefreshTTL)
	if err != nil {
		t.Fatal(err)
	}
	if accessJTI == refreshJTI {
		t.Fatal("token identifiers must differ")
	}
	if _, err = s.parse(access, "access"); err != nil {
		t.Fatalf("valid access rejected: %v", err)
	}
	if _, err = s.parse(access, "refresh"); err == nil {
		t.Fatal("access token accepted as refresh token")
	}
	if _, err = s.parse(refresh, "access"); err == nil {
		t.Fatal("refresh token accepted as access token")
	}
}

func TestExpiredAndMalformedTokensRejected(t *testing.T) {
	s := New(&sql.DB{}, "unit-test-secret-that-is-long-enough-32")
	issued := time.Now().Add(-2 * time.Minute)
	s.Now = func() time.Time { return issued }
	raw, _, err := s.token("user-1", "session-1", "access", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return issued.Add(2 * time.Minute) }
	if _, err = s.parse(raw, "access"); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err = s.parse("not-a-jwt", "access"); err == nil {
		t.Fatal("malformed token accepted")
	}
}
