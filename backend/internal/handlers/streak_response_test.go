package handlers_test

import (
	"encoding/json"
	"testing"

	"github.com/azdaev/quran-habit-bot/backend/internal/handlers"
)

// The WebApp reads these field names and this date format directly. Renaming a
// field or switching to RFC3339 would leave the week strip silently empty
// rather than failing anywhere the server can see.
func TestStreakResponse_JSONContract(t *testing.T) {
	resp := handlers.StreakResponse{
		CurrentStreak:    12,
		LongestStreak:    34,
		TotalPages:       1247,
		KhatmCount:       2,
		Repairable:       true,
		RepairableStreak: 12,
		Week: []handlers.DayResponse{
			{Date: "2026-07-17", Pages: 2, Repaired: false},
			{Date: "2026-07-18", Pages: 0, Repaired: true},
		},
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for _, key := range []string{
		"current_streak", "longest_streak", "total_pages", "khatm_count",
		"week", "repairable", "repairable_streak",
	} {
		if _, ok := got[key]; !ok {
			t.Errorf("response is missing %q", key)
		}
	}

	week, ok := got["week"].([]any)
	if !ok {
		t.Fatalf("week should be a JSON array, got %T", got["week"])
	}
	if len(week) != 2 {
		t.Fatalf("expected 2 days, got %d", len(week))
	}

	first, ok := week[0].(map[string]any)
	if !ok {
		t.Fatalf("a day should be a JSON object, got %T", week[0])
	}
	if first["date"] != "2026-07-17" {
		t.Errorf("date must stay YYYY-MM-DD, got %v", first["date"])
	}
	if first["pages"] != float64(2) {
		t.Errorf("pages = %v, want 2", first["pages"])
	}

	second := week[1].(map[string]any)
	if second["repaired"] != true {
		t.Errorf("repaired day lost its flag: %v", second["repaired"])
	}
}

// An empty week must serialise as [] and not null: the WebApp iterates it
// without a guard once the field is present.
func TestStreakResponse_EmptyWeekIsAnArray(t *testing.T) {
	raw, err := json.Marshal(handlers.StreakResponse{Week: []handlers.DayResponse{}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(got["week"]) != "[]" {
		t.Errorf("week = %s, want []", got["week"])
	}
}
