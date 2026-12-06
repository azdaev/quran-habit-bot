package models

import "time"

// User represents the user database model
type User struct {
	ID                 int64      `json:"id" db:"id"`
	City               string     `json:"city" db:"city"`
	LastPage           int        `json:"last_page" db:"last_page"`
	PagesPerPrayer     int        `json:"pages_per_prayer" db:"pages_per_prayer"`
	Language           string     `json:"language" db:"language"`
	IsActive           bool       `json:"is_active" db:"is_active"`
	EnabledPrayersMask int        `json:"enabled_prayers_mask" db:"enabled_prayers_mask"`
	BlockedAt          *time.Time `json:"blocked_at,omitempty" db:"blocked_at"`
	CreatedAt          time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at" db:"updated_at"`
	Theme              string     `json:"theme" db:"theme"`
}

// IsBlocked returns true if the user has blocked the bot (blocked_at is set).
func (u *User) IsBlocked() bool {
	return u.BlockedAt != nil
}

// UserSettingsResponse represents the response for user settings API
type UserSettingsResponse struct {
	ID                 int64    `json:"id"`
	City               string   `json:"city"`
	LastPage           int      `json:"last_page"`
	PagesPerPrayer     int      `json:"pages_per_prayer"`
	Language           string   `json:"language"`
	IsActive           bool     `json:"is_active"`
	EnabledPrayers     []string `json:"enabled_prayers"`
	EnabledPrayersMask int      `json:"enabled_prayers_mask"`
	Theme              string   `json:"theme"`
}

// UpdateCityRequest represents city update request
type UpdateCityRequest struct {
	City string `json:"city" binding:"required,min=1"`
}

// UpdateLanguageRequest represents language update request
type UpdateLanguageRequest struct {
	Language string `json:"language" binding:"required,oneof=ru en uz"`
}

// UpdatePagesPerPrayerRequest represents pages per prayer update request
type UpdatePagesPerPrayerRequest struct {
	PagesPerPrayer int `json:"pages_per_prayer" binding:"required,min=1,max=50"`
}

// UpdateActiveRequest represents user active status update request
type UpdateActiveRequest struct {
	IsActive bool `json:"is_active"`
}

// UpdateLastPageRequest represents last page update request
type UpdateLastPageRequest struct {
	LastPage int `json:"last_page" binding:"required,min=1,max=604"`
}

// UpdateEnabledPrayersRequest represents enabled prayers update request
type UpdateEnabledPrayersRequest struct {
	EnabledPrayers []string `json:"enabled_prayers" binding:"required,min=1"`
}

// UpdateThemeRequest represents theme update request
type UpdateThemeRequest struct {
	Theme string `json:"theme" binding:"required,oneof=auto light dark"`
}

// Prayer bit masks
const (
	PrayerMaskFajr    = 1 << 0                                                                                // 1
	PrayerMaskDhuhr   = 1 << 1                                                                                // 2
	PrayerMaskAsr     = 1 << 2                                                                                // 4
	PrayerMaskMaghrib = 1 << 3                                                                                // 8
	PrayerMaskIsha    = 1 << 4                                                                                // 16
	PrayerMaskAll     = PrayerMaskFajr | PrayerMaskDhuhr | PrayerMaskAsr | PrayerMaskMaghrib | PrayerMaskIsha // 31
)

// PrayerNamesToMask converts prayer names to a bit mask
func PrayerNamesToMask(prayers []string) int {
	mask := 0
	for _, prayer := range prayers {
		switch prayer {
		case "fajr":
			mask |= PrayerMaskFajr
		case "dhuhr":
			mask |= PrayerMaskDhuhr
		case "asr":
			mask |= PrayerMaskAsr
		case "maghrib":
			mask |= PrayerMaskMaghrib
		case "isha":
			mask |= PrayerMaskIsha
		}
	}
	return mask
}

// MaskToPrayerNames converts a bit mask to prayer names
func MaskToPrayerNames(mask int) []string {
	var prayers []string

	if mask&PrayerMaskFajr != 0 {
		prayers = append(prayers, "fajr")
	}
	if mask&PrayerMaskDhuhr != 0 {
		prayers = append(prayers, "dhuhr")
	}
	if mask&PrayerMaskAsr != 0 {
		prayers = append(prayers, "asr")
	}
	if mask&PrayerMaskMaghrib != 0 {
		prayers = append(prayers, "maghrib")
	}
	if mask&PrayerMaskIsha != 0 {
		prayers = append(prayers, "isha")
	}

	return prayers
}

// ValidatePrayerNames checks if all prayer names are valid
func ValidatePrayerNames(prayers []string) bool {
	validPrayers := map[string]bool{
		"fajr":    true,
		"dhuhr":   true,
		"asr":     true,
		"maghrib": true,
		"isha":    true,
	}

	for _, prayer := range prayers {
		if !validPrayers[prayer] {
			return false
		}
	}

	return len(prayers) > 0
}
