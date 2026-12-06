package model

import (
	"testing"
)

func TestPrayerNameToBitMask(t *testing.T) {
	tests := []struct {
		name     string
		prayer   PrayerName
		expected int
	}{
		{"Fajr", PrayerFajr, 1},
		{"Dhuhr", PrayerDhuhr, 2},
		{"Asr", PrayerAsr, 4},
		{"Maghrib", PrayerMaghrib, 8},
		{"Isha", PrayerIsha, 16},
		{"Invalid", PrayerName("invalid"), 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := prayerNameToBitMask(tt.prayer)
			if result != tt.expected {
				t.Errorf("prayerNameToBitMask(%s) = %d, want %d", tt.prayer, result, tt.expected)
			}
		})
	}
}

func TestPrayerNamesFromMask(t *testing.T) {
	tests := []struct {
		name     string
		mask     int
		expected []PrayerName
	}{
		{
			"All prayers",
			31,
			[]PrayerName{PrayerFajr, PrayerDhuhr, PrayerAsr, PrayerMaghrib, PrayerIsha},
		},
		{
			"Only Fajr",
			1,
			[]PrayerName{PrayerFajr},
		},
		{
			"Fajr and Maghrib",
			9, // 1 + 8
			[]PrayerName{PrayerFajr, PrayerMaghrib},
		},
		{
			"No prayers",
			0,
			[]PrayerName{},
		},
		{
			"Only Isha",
			16,
			[]PrayerName{PrayerIsha},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := PrayerNamesFromMask(tt.mask)
			if len(result) != len(tt.expected) {
				t.Errorf("PrayerNamesFromMask(%d) returned %d prayers, want %d", tt.mask, len(result), len(tt.expected))
				return
			}
			for i, prayer := range result {
				if prayer != tt.expected[i] {
					t.Errorf("PrayerNamesFromMask(%d)[%d] = %s, want %s", tt.mask, i, prayer, tt.expected[i])
				}
			}
		})
	}
}

func TestPrayerNamesToMask(t *testing.T) {
	tests := []struct {
		name     string
		prayers  []PrayerName
		expected int
	}{
		{
			"All prayers",
			[]PrayerName{PrayerFajr, PrayerDhuhr, PrayerAsr, PrayerMaghrib, PrayerIsha},
			31,
		},
		{
			"Only Fajr",
			[]PrayerName{PrayerFajr},
			1,
		},
		{
			"Fajr and Maghrib",
			[]PrayerName{PrayerFajr, PrayerMaghrib},
			9,
		},
		{
			"Empty list",
			[]PrayerName{},
			0,
		},
		{
			"Dhuhr and Asr",
			[]PrayerName{PrayerDhuhr, PrayerAsr},
			6, // 2 + 4
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := PrayerNamesToMask(tt.prayers)
			if result != tt.expected {
				t.Errorf("PrayerNamesToMask(%v) = %d, want %d", tt.prayers, result, tt.expected)
			}
		})
	}
}

func TestUserIsPrayerEnabled(t *testing.T) {
	tests := []struct {
		name     string
		mask     int
		prayer   PrayerName
		expected bool
	}{
		{"Fajr enabled in all", 31, PrayerFajr, true},
		{"Fajr enabled alone", 1, PrayerFajr, true},
		{"Fajr not enabled", 30, PrayerFajr, false},
		{"Maghrib enabled", 9, PrayerMaghrib, true},
		{"Isha not enabled", 15, PrayerIsha, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := &User{EnabledPrayersMask: tt.mask}
			result := user.IsPrayerEnabled(tt.prayer)
			if result != tt.expected {
				t.Errorf("User{mask: %d}.IsPrayerEnabled(%s) = %v, want %v", tt.mask, tt.prayer, result, tt.expected)
			}
		})
	}
}

func TestUserGetEnabledPrayers(t *testing.T) {
	tests := []struct {
		name     string
		mask     int
		expected []PrayerName
	}{
		{
			"All prayers",
			31,
			[]PrayerName{PrayerFajr, PrayerDhuhr, PrayerAsr, PrayerMaghrib, PrayerIsha},
		},
		{
			"Only Fajr",
			1,
			[]PrayerName{PrayerFajr},
		},
		{
			"Fajr and Maghrib",
			9,
			[]PrayerName{PrayerFajr, PrayerMaghrib},
		},
		{
			"No prayers",
			0,
			[]PrayerName{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := &User{EnabledPrayersMask: tt.mask}
			result := user.GetEnabledPrayers()
			if len(result) != len(tt.expected) {
				t.Errorf("User{mask: %d}.GetEnabledPrayers() returned %d prayers, want %d", tt.mask, len(result), len(tt.expected))
				return
			}
			for i, prayer := range result {
				if prayer != tt.expected[i] {
					t.Errorf("User{mask: %d}.GetEnabledPrayers()[%d] = %s, want %s", tt.mask, i, prayer, tt.expected[i])
				}
			}
		})
	}
}

func TestUserSetEnabledPrayers(t *testing.T) {
	tests := []struct {
		name         string
		prayers      []PrayerName
		expectedMask int
	}{
		{
			"All prayers",
			[]PrayerName{PrayerFajr, PrayerDhuhr, PrayerAsr, PrayerMaghrib, PrayerIsha},
			31,
		},
		{
			"Only Fajr",
			[]PrayerName{PrayerFajr},
			1,
		},
		{
			"Fajr and Maghrib",
			[]PrayerName{PrayerFajr, PrayerMaghrib},
			9,
		},
		{
			"Empty list",
			[]PrayerName{},
			0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := &User{}
			user.SetEnabledPrayers(tt.prayers)
			if user.EnabledPrayersMask != tt.expectedMask {
				t.Errorf("User.SetEnabledPrayers(%v) set mask to %d, want %d", tt.prayers, user.EnabledPrayersMask, tt.expectedMask)
			}
		})
	}
}

func TestPrayerMaskConstants(t *testing.T) {
	// Test that mask constants have correct values
	if PrayerMaskFajr != 1 {
		t.Errorf("PrayerMaskFajr = %d, want 1", PrayerMaskFajr)
	}
	if PrayerMaskDhuhr != 2 {
		t.Errorf("PrayerMaskDhuhr = %d, want 2", PrayerMaskDhuhr)
	}
	if PrayerMaskAsr != 4 {
		t.Errorf("PrayerMaskAsr = %d, want 4", PrayerMaskAsr)
	}
	if PrayerMaskMaghrib != 8 {
		t.Errorf("PrayerMaskMaghrib = %d, want 8", PrayerMaskMaghrib)
	}
	if PrayerMaskIsha != 16 {
		t.Errorf("PrayerMaskIsha = %d, want 16", PrayerMaskIsha)
	}
	if PrayerMaskAll != 31 {
		t.Errorf("PrayerMaskAll = %d, want 31", PrayerMaskAll)
	}
}
