package reading

import (
	"testing"
)

func TestGetSurahForPage(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name     string
		page     int
		wantNum  int
		wantName string
	}{
		{
			name:     "first page — Al-Fatihah",
			page:     1,
			wantNum:  1,
			wantName: "Al-Fatihah",
		},
		{
			name:     "page 2 — Al-Baqarah",
			page:     2,
			wantNum:  2,
			wantName: "Al-Baqarah",
		},
		{
			name:     "last page of Al-Baqarah",
			page:     49,
			wantNum:  2,
			wantName: "Al-Baqarah",
		},
		{
			name:     "start of Ali Imran",
			page:     50,
			wantNum:  3,
			wantName: "Ali 'Imran",
		},
		{
			name:     "middle of Quran — page 300",
			page:     300,
			wantNum:  18,
			wantName: "Al-Kahf",
		},
		{
			name:     "last page",
			page:     604,
			wantNum:  114,
			wantName: "An-Nas",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotNum, gotName := s.GetSurahForPage(tt.page, "")
			if gotNum != tt.wantNum {
				t.Errorf("GetSurahForPage(%d) num = %d, want %d", tt.page, gotNum, tt.wantNum)
			}
			if gotName != tt.wantName {
				t.Errorf("GetSurahForPage(%d) name = %q, want %q", tt.page, gotName, tt.wantName)
			}
		})
	}
}

func TestGetJuzForPage(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name    string
		page    int
		wantJuz int
	}{
		{
			name:    "first page — juz 1",
			page:    1,
			wantJuz: 1,
		},
		{
			name:    "page 21 — still juz 1",
			page:    21,
			wantJuz: 1,
		},
		{
			name:    "page 22 — juz 2 starts",
			page:    22,
			wantJuz: 2,
		},
		{
			name:    "middle of Quran",
			page:    300,
			wantJuz: 15,
		},
		{
			name:    "last page — juz 30",
			page:    604,
			wantJuz: 30,
		},
		{
			name:    "page 582 — juz 30 starts",
			page:    582,
			wantJuz: 30,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.GetJuzForPage(tt.page)
			if got != tt.wantJuz {
				t.Errorf("GetJuzForPage(%d) = %d, want %d", tt.page, got, tt.wantJuz)
			}
		})
	}
}

func TestCheckSurahMilestone(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name     string
		page     int
		wantNum  int
		wantName string
	}{
		{
			name:     "Al-Fatihah start page",
			page:     1,
			wantNum:  1,
			wantName: "Al-Fatihah",
		},
		{
			name:     "Al-Baqarah start page",
			page:     2,
			wantNum:  2,
			wantName: "Al-Baqarah",
		},
		{
			name:     "Ali Imran start page",
			page:     50,
			wantNum:  3,
			wantName: "Ali 'Imran",
		},
		{
			name:     "not a surah start — page 3",
			page:     3,
			wantNum:  0,
			wantName: "",
		},
		{
			name:     "not a surah start — page 100",
			page:     100,
			wantNum:  0,
			wantName: "",
		},
		{
			name:     "An-Nisa start page",
			page:     77,
			wantNum:  4,
			wantName: "An-Nisa",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotNum, gotName := s.CheckSurahMilestone(tt.page, "")
			if gotNum != tt.wantNum {
				t.Errorf("CheckSurahMilestone(%d) num = %d, want %d", tt.page, gotNum, tt.wantNum)
			}
			if gotName != tt.wantName {
				t.Errorf("CheckSurahMilestone(%d) name = %q, want %q", tt.page, gotName, tt.wantName)
			}
		})
	}
}

func TestCheckJuzMilestone(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name    string
		page    int
		wantJuz int
	}{
		{
			name:    "juz 1 start",
			page:    1,
			wantJuz: 1,
		},
		{
			name:    "juz 2 start",
			page:    22,
			wantJuz: 2,
		},
		{
			name:    "juz 30 start",
			page:    582,
			wantJuz: 30,
		},
		{
			name:    "not a juz start",
			page:    100,
			wantJuz: 0,
		},
		{
			name:    "not a juz start — page 23",
			page:    23,
			wantJuz: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.CheckJuzMilestone(tt.page)
			if got != tt.wantJuz {
				t.Errorf("CheckJuzMilestone(%d) = %d, want %d", tt.page, got, tt.wantJuz)
			}
		})
	}
}

func TestFormatPageContext(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name     string
		pages    []int
		language string
		juzLabel string
		want     string
	}{
		{
			name:     "single page — English",
			pages:    []int{1},
			language: "en",
			juzLabel: "Juz 1",
			want:     "1 · Surah Al-Fatihah · Juz 1",
		},
		{
			name:     "multiple pages — English",
			pages:    []int{50, 51},
			language: "en",
			juzLabel: "Juz 3",
			want:     "50-51 · Surah Ali 'Imran · Juz 3",
		},
		{
			name:     "single page — Russian",
			pages:    []int{100},
			language: "ru",
			juzLabel: "Джуз 5",
			want:     "100 · Сура Женщины · Джуз 5",
		},
		{
			name:     "multiple pages — Russian",
			pages:    []int{100, 101},
			language: "ru",
			juzLabel: "Джуз 5",
			want:     "100-101 · Сура Женщины · Джуз 5",
		},
		{
			name:     "single page — Uzbek",
			pages:    []int{300},
			language: "uz",
			juzLabel: "15-juz",
			want:     "300 · Sura Al-Kahf · 15-juz",
		},
		{
			name:     "multiple pages — Uzbek",
			pages:    []int{300, 301, 302},
			language: "uz",
			juzLabel: "15-juz",
			want:     "300-302 · Sura Al-Kahf · 15-juz",
		},
		{
			name:     "empty pages",
			pages:    []int{},
			language: "en",
			juzLabel: "Juz 1",
			want:     "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.FormatPageContext(tt.pages, tt.language, tt.juzLabel)
			if got != tt.want {
				t.Errorf("FormatPageContext(%v, %q) = %q, want %q", tt.pages, tt.language, got, tt.want)
			}
		})
	}
}

func TestFormatPageContext_DoesNotMutateInput(t *testing.T) {
	s := NewService(nil)
	pages := []int{51, 50}
	original := make([]int, len(pages))
	copy(original, pages)

	s.FormatPageContext(pages, "en", "Juz 3")

	for i := range pages {
		if pages[i] != original[i] {
			t.Errorf("FormatPageContext mutated input slice: got %v, original was %v", pages, original)
			return
		}
	}
}

func TestGetNextMilestone(t *testing.T) {
	s := NewService(nil)

	tests := []struct {
		name      string
		page      int
		language  string
		wantLabel string
		wantPages int
	}{
		{
			name:      "page 1 — next surah is closer (Al-Baqarah at page 2)",
			page:      1,
			language:  "en",
			wantLabel: "Surah Al-Baqarah",
			wantPages: 1,
		},
		{
			name:      "page 20 — juz 2 at 22 is closer than next surah at 50",
			page:      20,
			language:  "en",
			wantLabel: "Juz 2",
			wantPages: 2,
		},
		{
			name:      "page 20 — Russian locale",
			page:      20,
			language:  "ru",
			wantLabel: "Джуз 2",
			wantPages: 2,
		},
		{
			name:      "page 20 — Uzbek locale",
			page:      20,
			language:  "uz",
			wantLabel: "2-juz",
			wantPages: 2,
		},
		{
			name:      "page 49 — next surah Ali Imran at 50",
			page:      49,
			language:  "en",
			wantLabel: "Surah Ali 'Imran",
			wantPages: 1,
		},
		{
			name:      "page 49 — Russian",
			page:      49,
			language:  "ru",
			wantLabel: "Сура Семейство Имрана",
			wantPages: 1,
		},
		{
			name:      "last page — no more milestones",
			page:      604,
			language:  "en",
			wantLabel: "",
			wantPages: 0,
		},
		{
			name:      "page 292 — next surah Al-Kahf at 293",
			page:      292,
			language:  "en",
			wantLabel: "Surah Al-Kahf",
			wantPages: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotLabel, gotPages := s.GetNextMilestone(tt.page, tt.language)
			if gotLabel != tt.wantLabel {
				t.Errorf("GetNextMilestone(%d, %q) label = %q, want %q", tt.page, tt.language, gotLabel, tt.wantLabel)
			}
			if gotPages != tt.wantPages {
				t.Errorf("GetNextMilestone(%d, %q) pages = %d, want %d", tt.page, tt.language, gotPages, tt.wantPages)
			}
		})
	}
}
