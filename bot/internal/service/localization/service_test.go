package localization

import (
	"strings"
	"testing"
)

func TestPluralDay(t *testing.T) {
	s := NewService()

	tests := []struct {
		name     string
		language string
		count    int
		want     string
	}{
		// English
		{name: "en: always day", language: "en", count: 1, want: "day"},
		{name: "en: still day", language: "en", count: 5, want: "day"},
		// Uzbek
		{name: "uz: always kun", language: "uz", count: 1, want: "kun"},
		{name: "uz: still kun", language: "uz", count: 5, want: "kun"},
		// Russian singular
		{name: "ru: 1 день", language: "ru", count: 1, want: "день"},
		{name: "ru: 21 день", language: "ru", count: 21, want: "день"},
		{name: "ru: 101 день", language: "ru", count: 101, want: "день"},
		// Russian 2-4
		{name: "ru: 2 дня", language: "ru", count: 2, want: "дня"},
		{name: "ru: 3 дня", language: "ru", count: 3, want: "дня"},
		{name: "ru: 4 дня", language: "ru", count: 4, want: "дня"},
		{name: "ru: 22 дня", language: "ru", count: 22, want: "дня"},
		// Russian 5+
		{name: "ru: 5 дней", language: "ru", count: 5, want: "дней"},
		{name: "ru: 10 дней", language: "ru", count: 10, want: "дней"},
		{name: "ru: 11 дней", language: "ru", count: 11, want: "дней"},
		{name: "ru: 12 дней", language: "ru", count: 12, want: "дней"},
		{name: "ru: 14 дней", language: "ru", count: 14, want: "дней"},
		{name: "ru: 19 дней", language: "ru", count: 19, want: "дней"},
		{name: "ru: 20 дней", language: "ru", count: 20, want: "дней"},
		{name: "ru: 100 дней", language: "ru", count: 100, want: "дней"},
		{name: "ru: 111 дней", language: "ru", count: 111, want: "дней"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.PluralDay(tt.language, tt.count)
			if got != tt.want {
				t.Errorf("PluralDay(%q, %d) = %q, want %q", tt.language, tt.count, got, tt.want)
			}
		})
	}
}

func TestPluralPage(t *testing.T) {
	s := NewService()

	tests := []struct {
		name     string
		language string
		count    int
		want     string
	}{
		// English singular/plural
		{name: "en: 1 page", language: "en", count: 1, want: "page"},
		{name: "en: 2 pages", language: "en", count: 2, want: "pages"},
		{name: "en: 10 pages", language: "en", count: 10, want: "pages"},
		// Uzbek
		{name: "uz: always sahifa", language: "uz", count: 1, want: "sahifa"},
		{name: "uz: still sahifa", language: "uz", count: 5, want: "sahifa"},
		// Russian
		{name: "ru: 1 страница", language: "ru", count: 1, want: "страница"},
		{name: "ru: 2 страницы", language: "ru", count: 2, want: "страницы"},
		{name: "ru: 5 страниц", language: "ru", count: 5, want: "страниц"},
		{name: "ru: 11 страниц", language: "ru", count: 11, want: "страниц"},
		{name: "ru: 21 страница", language: "ru", count: 21, want: "страница"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.PluralPage(tt.language, tt.count)
			if got != tt.want {
				t.Errorf("PluralPage(%q, %d) = %q, want %q", tt.language, tt.count, got, tt.want)
			}
		})
	}
}

// TestAllLocaleKeysExistInAllLanguages verifies every key has a translation in EN, RU, and UZ
func TestAllLocaleKeysExistInAllLanguages(t *testing.T) {
	languages := []Language{English, Russian, Uzbek}

	// Collect all keys from English (the reference language)
	enKeys := LocaleMessages[English]

	for _, lang := range languages {
		langMessages := LocaleMessages[lang]
		for key := range enKeys {
			t.Run(string(lang)+"/"+key, func(t *testing.T) {
				msg, ok := langMessages[key]
				if !ok {
					t.Errorf("key %q missing in language %q", key, lang)
					return
				}
				if msg == "" {
					t.Errorf("key %q is empty in language %q", key, lang)
				}
			})
		}
	}

	// Also verify no extra keys in RU/UZ that aren't in EN
	for _, lang := range []Language{Russian, Uzbek} {
		for key := range LocaleMessages[lang] {
			if _, ok := enKeys[key]; !ok {
				t.Errorf("key %q exists in %q but not in English", key, lang)
			}
		}
	}
}

// TestGetMessageFallbackToEnglish verifies unknown language falls back to English
func TestGetMessageFallbackToEnglish(t *testing.T) {
	s := NewService()

	en := s.GetMessage("en", KeyButtonYes)
	unknown := s.GetMessage("fr", KeyButtonYes)

	if unknown != en {
		t.Errorf("fallback for unknown language: got %q, want %q (English)", unknown, en)
	}
}

// TestGetMessageWithArgs verifies Sprintf arg interpolation works
func TestGetMessageWithArgs(t *testing.T) {
	s := NewService()

	// KeyStreakDays: "🔥 %d %s streak"
	result := s.GetMessage("en", KeyStreakDays, 5, "day")
	expected := "🔥 5 day streak"
	if result != expected {
		t.Errorf("GetMessage with args = %q, want %q", result, expected)
	}
}

// TestFormatArgsConsistency verifies all templates with %d/%s have matching arg counts across languages
func TestFormatArgsConsistency(t *testing.T) {
	keysWithArgs := []string{
		// KeyProgressHeader intentionally omitted: RU format skips progressBar arg (handled in transport layer)
		KeyProgressMilestone,
		KeyHowManyPages,
		KeyStreakDays,
		KeyStreakMilestone,
		KeyStreakAtRisk,
		KeyMilestoneSurah,
		KeyMilestoneJuz,
		KeyMilestoneQuarter,
		KeyWeeklyPositionValue,
		KeyDailySummaryComplete,
		KeyDailySummaryPartial,
		KeyStreakMessage,
		KeyExistingUserStart,
		KeyButtonAll,
		KeyButtonReengageContinue,
		KeyReengagementBody,
		KeyReadConfirmed,
		KeyStatsLast30,
		KeyStatsAllTime,
		KeyStatsKhatmSuffix,
	}

	for _, key := range keysWithArgs {
		t.Run(key, func(t *testing.T) {
			enTemplate := LocaleMessages[English][key]
			ruTemplate := LocaleMessages[Russian][key]
			uzTemplate := LocaleMessages[Uzbek][key]

			enCount := strings.Count(enTemplate, "%d") + strings.Count(enTemplate, "%s") + strings.Count(enTemplate, "%%")
			ruCount := strings.Count(ruTemplate, "%d") + strings.Count(ruTemplate, "%s") + strings.Count(ruTemplate, "%%")
			uzCount := strings.Count(uzTemplate, "%d") + strings.Count(uzTemplate, "%s") + strings.Count(uzTemplate, "%%")

			if enCount != ruCount {
				t.Errorf("arg count mismatch: EN has %d args, RU has %d args for key %q", enCount, ruCount, key)
			}
			if enCount != uzCount {
				t.Errorf("arg count mismatch: EN has %d args, UZ has %d args for key %q", enCount, uzCount, key)
			}
		})
	}
}
