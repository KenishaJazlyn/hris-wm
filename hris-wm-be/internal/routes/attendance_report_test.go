package routes

import "testing"

func TestAttendanceDayStatus(t *testing.T) {
	tests := []struct {
		name                string
		off                 bool
		date, in, out, want string
	}{
		{"off", true, "2026-12-07", "", "", "Off"},
		{"complete", false, "2026-12-07", "09:00", "17:00", "Complete"},
		{"future", false, "2026-12-09", "", "", "Pending"},
		{"today", false, "2026-12-08", "", "", "Pending"},
		{"absent", false, "2026-12-07", "", "", "Absent"},
		{"missing in", false, "2026-12-07", "", "17:00", "Missing In"},
		{"missing out", false, "2026-12-07", "09:00", "", "Missing Out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := attendanceDayStatus(tt.off, tt.date, "2026-12-08", tt.in, tt.out); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
