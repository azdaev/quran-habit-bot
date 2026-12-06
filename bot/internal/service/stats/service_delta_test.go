package stats

import (
	"testing"
	"time"
)

func TestComputeSummaryStats_Deltas(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	activity := map[time.Time]int{
		today:                    4, // current window
		today.AddDate(0, 0, -10): 2, // current window
		today.AddDate(0, 0, -40): 3, // prior window (days -59..-30)
		today.AddDate(0, 0, -80): 9, // outside both windows — must not count
	}

	s := computeSummaryStats(activity, 7)

	if s.TotalPages != 6 {
		t.Fatalf("TotalPages = %d, want 6", s.TotalPages)
	}
	// current 6 − prior 3 = 3
	if s.TotalPagesDelta != 3 {
		t.Fatalf("TotalPagesDelta = %d, want 3", s.TotalPagesDelta)
	}
	// (6 − 3) / 30 = 0.1
	if got := s.AvgPerDayDelta; got < 0.09 || got > 0.11 {
		t.Fatalf("AvgPerDayDelta = %v, want ≈0.1", got)
	}
	if s.Streak != 7 {
		t.Fatalf("Streak = %d, want 7", s.Streak)
	}
}
