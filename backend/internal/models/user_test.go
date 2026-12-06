package models

import (
	"testing"
)

func TestPrayerNamesToMask(t *testing.T) {
	tests := []struct {
		name     string
		prayers  []string
		expected int
	}{
		{
			"All prayers",
			[]string{"fajr", "dhuhr", "asr", "maghrib", "isha"},
			31,
		},
		{
			"Only fajr",
			[]string{"fajr"},
			1,
		},
		{
			"Fajr and Maghrib",
			[]string{"fajr", "maghrib"},
			9,
		},
		{
			"Empty list",
			[]string{},
			0,
		},
		{
			"Dhuhr and Asr",
			[]string{"dhuhr", "asr"},
			6,
		},
		{
			"Invalid prayer names ignored",
			[]string{"fajr", "invalid", "dhuhr"},
			3,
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

func TestMaskToPrayerNames(t *testing.T) {
	tests := []struct {
		name     string
		mask     int
		expected []string
	}{
		{
			"All prayers",
			31,
			[]string{"fajr", "dhuhr", "asr", "maghrib", "isha"},
		},
		{
			"Only fajr",
			1,
			[]string{"fajr"},
		},
		{
			"Fajr and Maghrib",
			9,
			[]string{"fajr", "maghrib"},
		},
		{
			"No prayers",
			0,
			[]string{},
		},
		{
			"Only isha",
			16,
			[]string{"isha"},
		},
		{
			"Dhuhr and Asr",
			6,
			[]string{"dhuhr", "asr"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskToPrayerNames(tt.mask)
			if len(result) != len(tt.expected) {
				t.Errorf("MaskToPrayerNames(%d) returned %d prayers, want %d", tt.mask, len(result), len(tt.expected))
				return
			}
			for i, prayer := range result {
				if prayer != tt.expected[i] {
					t.Errorf("MaskToPrayerNames(%d)[%d] = %s, want %s", tt.mask, i, prayer, tt.expected[i])
				}
			}
		})
	}
}

func TestValidatePrayerNames(t *testing.T) {
	tests := []struct {
		name     string
		prayers  []string
		expected bool
	}{
		{
			"All valid prayers",
			[]string{"fajr", "dhuhr", "asr", "maghrib", "isha"},
			true,
		},
		{
			"Single valid prayer",
			[]string{"fajr"},
			true,
		},
		{
			"Empty list",
			[]string{},
			false,
		},
		{
			"Invalid prayer name",
			[]string{"invalid"},
			false,
		},
		{
			"Mix of valid and invalid",
			[]string{"fajr", "invalid", "dhuhr"},
			false,
		},
		{
			"Valid subset",
			[]string{"fajr", "maghrib"},
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidatePrayerNames(tt.prayers)
			if result != tt.expected {
				t.Errorf("ValidatePrayerNames(%v) = %v, want %v", tt.prayers, result, tt.expected)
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

func TestPrayerNamesToMaskRoundTrip(t *testing.T) {
	// Test that converting to mask and back yields the same prayers
	prayers := []string{"fajr", "dhuhr", "asr", "maghrib", "isha"}

	mask := PrayerNamesToMask(prayers)
	result := MaskToPrayerNames(mask)

	if len(result) != len(prayers) {
		t.Errorf("Round trip failed: got %d prayers, want %d", len(result), len(prayers))
		return
	}

	for i, prayer := range result {
		if prayer != prayers[i] {
			t.Errorf("Round trip failed at index %d: got %s, want %s", i, prayer, prayers[i])
		}
	}
}
