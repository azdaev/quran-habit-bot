package models

import (
	"time"
)

type PrayerTaskStatus string

const (
	PrayerTaskStatusPending   PrayerTaskStatus = "pending"
	PrayerTaskStatusCompleted PrayerTaskStatus = "completed"
	PrayerTaskStatusFailed    PrayerTaskStatus = "failed"
	PrayerTaskStatusCancelled PrayerTaskStatus = "cancelled"
)

type PrayerName string

const (
	PrayerFajr    PrayerName = "fajr"
	PrayerDhuhr   PrayerName = "dhuhr"
	PrayerAsr     PrayerName = "asr"
	PrayerMaghrib PrayerName = "maghrib"
	PrayerIsha    PrayerName = "isha"
)

// Mask returns the enabled-prayers bit mask for this prayer (0 if unknown).
func (p PrayerName) Mask() int {
	switch p {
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
	}
	return 0
}

type PrayerTask struct {
	ID            int64            `db:"id" json:"id"`
	UserID        int64            `db:"user_id" json:"user_id"`
	ScheduledTime time.Time        `db:"scheduled_time" json:"scheduled_time"`
	PrayerName    PrayerName       `db:"prayer_name" json:"prayer_name"`
	Status        PrayerTaskStatus `db:"status" json:"status"`
	CreatedAt     time.Time        `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time        `db:"updated_at" json:"updated_at"`
	Attempts      int              `db:"attempts" json:"attempts"`
	ErrorMessage  *string          `db:"error_message" json:"error_message,omitempty"`
}
