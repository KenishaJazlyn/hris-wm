package routes

import "testing"

func TestLoginClientHashIgnoresPortAndDoesNotExposeIP(t *testing.T) {
	a := loginClientHash("192.0.2.10:1234")
	b := loginClientHash("192.0.2.10:5678")
	if a != b || len(a) != 64 || a == "192.0.2.10" {
		t.Fatalf("unexpected client hash: %q, %q", a, b)
	}
	if a == loginClientHash("192.0.2.11:1234") {
		t.Fatal("distinct clients share a hash")
	}
}
