package routes

import (
	"strings"
	"testing"
)

func TestAuditDisplaySummaryBranchStatus(t *testing.T) {
	before := []byte(`{"name":"Surabaya","status":"Active","fixedDays":[1,2,3,4,5]}`)
	after := []byte(`{"name":"Surabaya","status":"Inactive","fixedDays":[1,2,3,4,5]}`)
	got := auditDisplaySummary("QA Superadmin", "branch.updated", "branch", "3N1iB0TM4JMP1a5uFYiq1rVwLsu", "", before, after)
	want := "QA Superadmin mengubah status branch Surabaya menjadi nonaktif."
	if got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
	if strings.Contains(got, "3N1iB0TM4JMP1a5uFYiq1rVwLsu") || strings.Contains(got, "fixedDays") {
		t.Fatalf("summary exposes technical data: %q", got)
	}
}

func TestAuditDisplaySummaryLegacyRoles(t *testing.T) {
	got := auditDisplaySummary("Admin", "user.roles_changed", "user", "id", "Rina", nil, nil)
	if got != "Admin memperbarui role akun Rina." {
		t.Fatalf("legacy summary = %q", got)
	}
}

func TestNotificationBody(t *testing.T) {
	got := notificationBody("Manpower Request", "MR-123 — Backend Engineer", "Need Revision", "HR Manager", "Perjelas kebutuhan posisi")
	want := "Manpower Request \"MR-123 — Backend Engineer\" perlu direvisi oleh HR Manager. Catatan: Perjelas kebutuhan posisi"
	if got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}
