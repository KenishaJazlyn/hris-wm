package routes

import "testing"

func TestAttendanceStreakWindows(t *testing.T) {
	valid := func(date string) attendanceStreakDay { return attendanceStreakDay{date: date, valid: true} }
	tests := []struct {
		name     string
		days     []attendanceStreakDay
		credited map[string]bool
		want     int
	}{
		{"six workdays with off", []attendanceStreakDay{valid("2026-12-01"), valid("2026-12-02"), {date: "2026-12-03", off: true}, valid("2026-12-04"), valid("2026-12-05"), valid("2026-12-06"), valid("2026-12-07")}, nil, 1},
		{"missing clock breaks streak", []attendanceStreakDay{valid("2026-12-01"), valid("2026-12-02"), {date: "2026-12-03"}, valid("2026-12-04"), valid("2026-12-05"), valid("2026-12-06"), valid("2026-12-07")}, nil, 0},
		{"missing scheduled date breaks streak", []attendanceStreakDay{valid("2026-12-01"), valid("2026-12-02"), valid("2026-12-04"), valid("2026-12-05"), valid("2026-12-06"), valid("2026-12-07")}, nil, 0},
		{"two disjoint rewards", []attendanceStreakDay{valid("2026-12-01"), valid("2026-12-02"), valid("2026-12-03"), valid("2026-12-04"), valid("2026-12-05"), valid("2026-12-06"), valid("2026-12-07"), valid("2026-12-08"), valid("2026-12-09"), valid("2026-12-10"), valid("2026-12-11"), valid("2026-12-12")}, nil, 2},
		{"previous reward does not duplicate", []attendanceStreakDay{valid("2026-12-01"), valid("2026-12-02"), valid("2026-12-03"), valid("2026-12-04"), valid("2026-12-05"), valid("2026-12-06")}, map[string]bool{"2026-12-06": true}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := attendanceStreakWindows(tt.days, tt.credited)
			if len(got) != tt.want {
				t.Fatalf("got %d windows, want %d", len(got), tt.want)
			}
		})
	}
}
