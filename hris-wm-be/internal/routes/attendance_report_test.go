package routes

import (
	"testing"
	"time"
)

func TestIsClockInLate(t *testing.T) {
	loc := attendanceZone()
	onTime := time.Date(2026, 12, 18, 9, 5, 0, 0, loc)
	if isClockInLate("2026-12-18", "09:00", onTime) {
		t.Fatalf("expected 09:05:00 to be on time")
	}
	justLate := time.Date(2026, 12, 18, 9, 5, 1, 0, loc)
	if !isClockInLate("2026-12-18", "09:00", justLate) {
		t.Fatalf("expected 09:05:01 to be late")
	}
	if isClockInLateHHMM("09:00", "09:05") {
		t.Fatalf("expected 09:05 HHMM to be on time")
	}
	if !isClockInLateHHMM("09:00", "09:06") {
		t.Fatalf("expected 09:06 HHMM to be late")
	}
}

func TestIsWithinOvernightCutoff(t *testing.T) {
	loc := attendanceZone()
	beforeCutoff := time.Date(2026, 12, 18, 7, 59, 0, 0, loc)
	atCutoff := time.Date(2026, 12, 18, 8, 0, 0, 0, loc)
	if !isWithinOvernightCutoff("2026-12-18", "08:00", false, beforeCutoff) {
		t.Fatalf("expected 07:59 to be within 08:00 cutoff")
	}
	if isWithinOvernightCutoff("2026-12-18", "08:00", false, atCutoff) {
		t.Fatalf("expected 08:00 to be past 08:00 cutoff")
	}
	if !isWithinOvernightCutoff("2026-12-18", "", true, atCutoff) {
		t.Fatalf("expected OFF day to allow overnight clock out")
	}
}

func TestIsClockOutEarly(t *testing.T) {
	loc := attendanceZone()
	earlySameDay := time.Date(2026, 12, 18, 16, 59, 0, 0, loc)
	onTimeSameDay := time.Date(2026, 12, 18, 17, 0, 0, 0, loc)
	if !isClockOutEarly("2026-12-18", "09:00", "17:00", earlySameDay) {
		t.Fatalf("expected 16:59 to be early out for 09:00-17:00")
	}
	if isClockOutEarly("2026-12-18", "09:00", "17:00", onTimeSameDay) {
		t.Fatalf("expected 17:00 to not be early out for 09:00-17:00")
	}
	earlyOvernight := time.Date(2026, 12, 19, 5, 59, 0, 0, loc)
	onTimeOvernight := time.Date(2026, 12, 19, 6, 0, 0, 0, loc)
	if !isClockOutEarly("2026-12-18", "22:00", "06:00", earlyOvernight) {
		t.Fatalf("expected 05:59 next day to be early out for 22:00-06:00")
	}
	if isClockOutEarly("2026-12-18", "22:00", "06:00", onTimeOvernight) {
		t.Fatalf("expected 06:00 next day to not be early out for 22:00-06:00")
	}
	if !isClockOutEarlyHHMM("2026-12-18", "22:00", "06:00", "05:59", "2026-12-19") {
		t.Fatalf("expected 05:59 HHMM next day to be early out")
	}
	if isClockOutEarlyHHMM("2026-12-18", "22:00", "06:00", "06:00", "2026-12-19") {
		t.Fatalf("expected 06:00 HHMM next day to not be early out")
	}
}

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
