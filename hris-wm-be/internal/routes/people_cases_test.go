package routes

import (
	"testing"
	"time"
)

func TestPeopleCaseTransitions(t *testing.T) {
	cases := []struct{ kind, from, action, want string }{
		{"loan", "Submitted", "start-review", "Under Review"}, {"loan", "Under Review", "request-revision", "Need Revision"}, {"loan", "Need Revision", "resubmit", "Submitted"}, {"loan", "Rejected", "resubmit", ""},
		{"legal", "Submitted", "start-review", "In Review"}, {"legal", "In Review", "request-info", "Menunggu Info"}, {"legal", "Menunggu Info", "respond", "In Review"}, {"legal", "Dalam Pembuatan", "done", "Done"}, {"legal", "Done", "start-review", ""},
		{"referral", "Submitted", "screened", "Lolos Seleksi Berkas"}, {"referral", "Lolos Seleksi Berkas", "hiring", "Hiring in Progress"}, {"referral", "Hiring in Progress", "hired", "Hired"}, {"referral", "Submitted", "not-selected", "Not Selected"}, {"referral", "Hired", "not-selected", ""}, {"referral", "Submitted", "hired", ""},
	}
	for _, tc := range cases {
		if got := nextCaseStatus(tc.kind, tc.from, tc.action); got != tc.want {
			t.Errorf("%s %s/%s: got %q, want %q", tc.kind, tc.from, tc.action, got, tc.want)
		}
	}
}
func TestLoanRequiresConsentAndValidNIK(t *testing.T) {
	d := map[string]any{"name": "Employee", "nik": "1234567890123456", "position": "Staff", "division": "HR", "hireDate": "2020-01-01", "purpose": "Keperluan keluarga", "paymentPlan": "Potong Gaji Bulanan", "monthlySalary": float64(5000000), "amount": float64(10000000), "tenor": float64(12), "consent": false}
	if got := validDetails("loan", d); got == "" {
		t.Fatal("unchecked consent accepted")
	}
	d["consent"] = true
	d["nik"] = "123"
	if got := validDetails("loan", d); got == "" {
		t.Fatal("invalid NIK accepted")
	}
	d["nik"] = "1234567890123456"
	if got := validDetails("loan", d); got != "" {
		t.Fatalf("valid loan rejected: %s", got)
	}
	d["tenureMonths"] = float64(99)
	if got := validDetails("loan", d); got == "" {
		t.Fatal("client-supplied tenure accepted")
	}
}

func TestTenureMonthsIsDistinctFromLoanTenor(t *testing.T) {
	hire := time.Date(2024, 1, 20, 0, 0, 0, 0, time.UTC)
	if got := tenureMonths(hire, time.Date(2025, 2, 19, 0, 0, 0, 0, time.UTC)); got != 12 {
		t.Fatalf("got %d months, want 12", got)
	}
	if got := tenureMonths(hire, time.Date(2025, 2, 20, 0, 0, 0, 0, time.UTC)); got != 13 {
		t.Fatalf("got %d months, want 13", got)
	}
}
