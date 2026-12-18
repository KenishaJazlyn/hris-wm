package routes

import (
	"net/http"
	"strings"
	"testing"
)

func TestResolveEffectiveBranchMidMonthTransfer(t *testing.T) {
	transfers := []branchTransferWindow{
		{FromBranchID: "branch-a", ToBranchID: "branch-b", EffectiveDate: "2026-12-15", Status: "Scheduled"},
		{FromBranchID: "branch-b", ToBranchID: "branch-c", EffectiveDate: "2026-12-20", Status: "Cancelled"},
	}

	if got := resolveEffectiveBranch("branch-a", transfers, "2026-12-01"); got != "branch-a" {
		t.Fatalf("expected branch-a on 2026-12-01, got %s", got)
	}
	if got := resolveEffectiveBranch("branch-a", transfers, "2026-12-14"); got != "branch-a" {
		t.Fatalf("expected branch-a on 2026-12-14, got %s", got)
	}
	if got := resolveEffectiveBranch("branch-a", transfers, "2026-12-15"); got != "branch-b" {
		t.Fatalf("expected branch-b on 2026-12-15, got %s", got)
	}
	if got := resolveEffectiveBranch("branch-a", transfers, "2026-12-25"); got != "branch-b" {
		t.Fatalf("expected branch-b on 2026-12-25 (cancelled transfer ignored), got %s", got)
	}
	// Already applied transfer where directory branch_id is now branch-b
	applied := []branchTransferWindow{
		{FromBranchID: "branch-a", ToBranchID: "branch-b", EffectiveDate: "2026-12-15", Status: "Applied"},
	}
	if got := resolveEffectiveBranch("branch-b", applied, "2026-12-10"); got != "branch-a" {
		t.Fatalf("expected historical branch-a on 2026-12-10, got %s", got)
	}
	if got := resolveEffectiveBranch("branch-b", applied, "2026-12-15"); got != "branch-b" {
		t.Fatalf("expected branch-b on 2026-12-15, got %s", got)
	}
}

func TestValidateShiftDraftRequest(t *testing.T) {
	catalog := map[string]shiftTypeCatalogEntry{
		"P": {Code: "P", Name: "Pagi", Start: "08:00", End: "16:00", Off: false},
		"O": {Code: "O", Name: "Off", Start: "", End: "", Off: true},
	}
	today := "2026-12-10"

	t.Run("valid working and off shifts", func(t *testing.T) {
		req := shiftDraftRequest{
			Month:    "2026-12",
			BranchID: "b1",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-10", Code: "P", Version: 0},
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-11", Code: "o", Version: 1},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); msg != "" || status != 0 {
			t.Fatalf("expected valid, got %d: %s", status, msg)
		}
	})

	t.Run("rejects unknown shift code", func(t *testing.T) {
		req := shiftDraftRequest{
			Month: "2026-12",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-12", Code: "Z"},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); status != http.StatusBadRequest || !strings.Contains(msg, "tidak dikenal") {
			t.Fatalf("expected unknown code 400, got %d: %s", status, msg)
		}
	})

	t.Run("rejects date outside month", func(t *testing.T) {
		req := shiftDraftRequest{
			Month: "2026-12",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2027-01-01", Code: "P"},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); status != http.StatusBadRequest || !strings.Contains(msg, "luar bulan") {
			t.Fatalf("expected out-of-month 400, got %d: %s", status, msg)
		}
	})

	t.Run("rejects past date", func(t *testing.T) {
		req := shiftDraftRequest{
			Month: "2026-12",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-09", Code: "P"},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); status != http.StatusBadRequest || !strings.Contains(msg, "sudah lewat") {
			t.Fatalf("expected past date 400, got %d: %s", status, msg)
		}
	})

	t.Run("rejects duplicate entry", func(t *testing.T) {
		req := shiftDraftRequest{
			Month: "2026-12",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-12", Code: "P"},
				{EmployeeID: "e1", BranchID: "b1", WorkDate: "2026-12-12", Code: "O"},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); status != http.StatusBadRequest || !strings.Contains(msg, "duplikat") {
			t.Fatalf("expected duplicate 400, got %d: %s", status, msg)
		}
	})

	t.Run("rejects out-of-scope branch", func(t *testing.T) {
		req := shiftDraftRequest{
			Month:    "2026-12",
			BranchID: "b1",
			Entries: []shiftDraftEntry{
				{EmployeeID: "e1", BranchID: "b2", WorkDate: "2026-12-12", Code: "P"},
			},
		}
		if msg, status := validateShiftDraftRequest(req, today, catalog); status != http.StatusBadRequest || !strings.Contains(msg, "luar scope") {
			t.Fatalf("expected branch scope 400, got %d: %s", status, msg)
		}
	})
}
