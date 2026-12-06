package model

import "time"

const (
	ThemeAuto  = "auto"
	ThemeLight = "light"
	ThemeDark  = "dark"
)

const (
	// Prayer bit masks
	PrayerMaskFajr    = 1 << 0                                                                                // 1
	PrayerMaskDhuhr   = 1 << 1                                                                                // 2
	PrayerMaskAsr     = 1 << 2                                                                                // 4
	PrayerMaskMaghrib = 1 << 3                                                                                // 8
	PrayerMaskIsha    = 1 << 4                                                                                // 16
	PrayerMaskAll     = PrayerMaskFajr | PrayerMaskDhuhr | PrayerMaskAsr | PrayerMaskMaghrib | PrayerMaskIsha // 31

	// PrayerMaskDaytime is dhuhr + asr + maghrib.
	PrayerMaskDaytime = PrayerMaskDhuhr | PrayerMaskAsr | PrayerMaskMaghrib // 14
)

type User struct {
	ID                 int64
	City               string
	LastPage           int
	PagesPerPrayer     int
	Language           string
	IsActive           bool
	EnabledPrayersMask int
	BlockedAt          *time.Time
	Theme              string
}

// IsBlocked returns true if the user has blocked the bot (blocked_at is set).
func (u *User) IsBlocked() bool {
	return u.BlockedAt != nil
}

// IsPrayerEnabled checks if a specific prayer is enabled for the user
func (u *User) IsPrayerEnabled(prayer PrayerName) bool {
	mask := prayerNameToBitMask(prayer)
	return (u.EnabledPrayersMask & mask) != 0
}

// GetEnabledPrayers returns a slice of enabled prayer names
func (u *User) GetEnabledPrayers() []PrayerName {
	var enabled []PrayerName

	if u.IsPrayerEnabled(PrayerFajr) {
		enabled = append(enabled, PrayerFajr)
	}
	if u.IsPrayerEnabled(PrayerDhuhr) {
		enabled = append(enabled, PrayerDhuhr)
	}
	if u.IsPrayerEnabled(PrayerAsr) {
		enabled = append(enabled, PrayerAsr)
	}
	if u.IsPrayerEnabled(PrayerMaghrib) {
		enabled = append(enabled, PrayerMaghrib)
	}
	if u.IsPrayerEnabled(PrayerIsha) {
		enabled = append(enabled, PrayerIsha)
	}

	return enabled
}

// SetEnabledPrayers sets the enabled prayers from a slice of prayer names
func (u *User) SetEnabledPrayers(prayers []PrayerName) {
	u.EnabledPrayersMask = 0
	for _, prayer := range prayers {
		u.EnabledPrayersMask |= prayerNameToBitMask(prayer)
	}
}

// prayerNameToBitMask converts a prayer name to its bit mask
func prayerNameToBitMask(prayer PrayerName) int {
	switch prayer {
	case PrayerFajr:
		return PrayerMaskFajr
	case PrayerDhuhr:
		return PrayerMaskDhuhr
	case PrayerAsr:
		return PrayerMaskAsr
	case PrayerMaghrib:
		return PrayerMaskMaghrib
	case PrayerIsha:
		return PrayerMaskIsha
	default:
		return 0
	}
}

// PrayerNamesFromMask returns prayer names from a bit mask
func PrayerNamesFromMask(mask int) []PrayerName {
	var prayers []PrayerName

	if mask&PrayerMaskFajr != 0 {
		prayers = append(prayers, PrayerFajr)
	}
	if mask&PrayerMaskDhuhr != 0 {
		prayers = append(prayers, PrayerDhuhr)
	}
	if mask&PrayerMaskAsr != 0 {
		prayers = append(prayers, PrayerAsr)
	}
	if mask&PrayerMaskMaghrib != 0 {
		prayers = append(prayers, PrayerMaghrib)
	}
	if mask&PrayerMaskIsha != 0 {
		prayers = append(prayers, PrayerIsha)
	}

	return prayers
}

// PrayerNamesToMask converts prayer names to a bit mask
func PrayerNamesToMask(prayers []PrayerName) int {
	mask := 0
	for _, prayer := range prayers {
		mask |= prayerNameToBitMask(prayer)
	}
	return mask
}
