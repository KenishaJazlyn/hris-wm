package routes

import (
	"testing"
	"time"
)

func TestAttendanceRetentionCutoff(t *testing.T) {
	wib := time.FixedZone("WIB", 7*60*60)
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{
			name: "december keeps sep oct nov dec",
			now:  time.Date(2026, 12, 18, 23, 30, 0, 0, wib),
			want: "2026-09-01",
		},
		{
			name: "january wraps to previous year october",
			now:  time.Date(2027, 1, 1, 0, 5, 0, 0, wib),
			want: "2026-10-01",
		},
		{
			name: "utc late evening crosses into next jakarta month",
			now:  time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC), // 2027-01-01 01:00 WIB
			want: "2026-10-01",
		},
		{
			name: "end of march handles february cleanly",
			now:  time.Date(2026, 3, 31, 12, 0, 0, 0, wib),
			want: "2025-12-01",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := attendanceRetentionCutoff(tc.now); got != tc.want {
				t.Fatalf("attendanceRetentionCutoff(%v) = %s, want %s", tc.now, got, tc.want)
			}
		})
	}
}
