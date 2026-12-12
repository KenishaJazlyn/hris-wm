package routes

import (
	"strings"
	"testing"
)

func TestManpowerAuditSummary(t *testing.T) {
	before := manpowerRequest{ID: "technical-id", RequestNumber: "MPR-123", Position: "Backend Engineer", Headcount: 1, ApprovalStatus: "Need Revision"}
	after := before
	after.Headcount = 2
	got := manpowerAuditSummary("Rina", "manpower.revision_updated", before, after, "")
	if got != "Rina merevisi Manpower Request MPR-123 untuk posisi Backend Engineer: jumlah kebutuhan menjadi 2." {
		t.Fatalf("revision summary = %q", got)
	}
	if strings.Contains(got, "technical-id") {
		t.Fatalf("summary exposes technical ID: %q", got)
	}
	got = manpowerAuditSummary("HR Manager", "manpower.revision_requested", after, after, "Tambahkan kualifikasi")
	if got != "HR Manager meminta revisi Manpower Request MPR-123 untuk posisi Backend Engineer. Catatan: Tambahkan kualifikasi" {
		t.Fatalf("review summary = %q", got)
	}
}

func TestManpowerAuditDisplayKeepsStoredSummaryAfterActorRename(t *testing.T) {
	summary := "Rina mengajukan Manpower Request MPR-123 untuk posisi Backend Engineer untuk ditinjau."
	got := auditDisplaySummary("Rina Baru", "manpower.submitted", "manpower_request", "technical-id", summary, nil, nil)
	if got != summary {
		t.Fatalf("display summary = %q", got)
	}
}

func TestManpowerAuditAllActionsHaveReadableSummary(t *testing.T) {
	request := manpowerRequest{ID: "technical-id", RequestNumber: "MPR-123", Position: "Backend Engineer", RecruitmentStage: "HR Interview"}
	for _, action := range []string{
		"manpower.draft_created", "manpower.draft_updated", "manpower.revision_updated",
		"manpower.submitted", "manpower.resubmitted", "manpower.review_started",
		"manpower.approved", "manpower.rejected", "manpower.revision_requested",
		"manpower.stage_advanced", "manpower.held", "manpower.continued", "manpower.closed",
	} {
		got := manpowerAuditSummary("Rina", action, request, request, "")
		if !strings.Contains(got, "Manpower Request MPR-123") || strings.Contains(got, "technical-id") {
			t.Errorf("%s: unexpected summary %q", action, got)
		}
	}
}
