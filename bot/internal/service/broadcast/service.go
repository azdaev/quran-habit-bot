package broadcast

import (
	"context"
	"fmt"
)

// Segment describes a logical broadcast audience.
type Segment int

const (
	SegmentAll Segment = iota + 1
	SegmentNoCity
	SegmentInactive30d
)

// Callback data constants for Telegram inline buttons.
const (
	CallbackAll         = "broadcast_seg_all"
	CallbackNoCity      = "broadcast_seg_no_city"
	CallbackInactive30d = "broadcast_seg_inactive_30d"
	CallbackConfirmYes  = "broadcast_confirm_yes"
	CallbackConfirmNo   = "broadcast_confirm_no"
)

// Repository defines the subset of repository methods needed for broadcasts.
type Repository interface {
	GetActiveNonBlockedUserIDs(ctx context.Context) ([]int64, error)
	GetUserIDsWithoutCity(ctx context.Context) ([]int64, error)
	GetUserIDsInactive(ctx context.Context, days int) ([]int64, error)
	CreateBroadcastTasks(ctx context.Context, recipientIDs []int64, text string) error
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SegmentFromCallbackData maps Telegram callback data to a Segment.
func (s *Service) SegmentFromCallbackData(data string) (Segment, bool) {
	switch data {
	case CallbackAll:
		return SegmentAll, true
	case CallbackNoCity:
		return SegmentNoCity, true
	case CallbackInactive30d:
		return SegmentInactive30d, true
	default:
		return 0, false
	}
}

// HumanName returns a human‑readable description of the segment.
func (seg Segment) HumanName() string {
	switch seg {
	case SegmentAll:
		return "все пользователи"
	case SegmentNoCity:
		return "пользователи без указанного города"
	case SegmentInactive30d:
		return "пользователи, не читавшие 30 дней и более"
	default:
		return "неизвестный сегмент"
	}
}

// GetRecipientIDs returns user IDs for a given segment.
func (s *Service) GetRecipientIDs(ctx context.Context, seg Segment) ([]int64, error) {
	switch seg {
	case SegmentAll:
		return s.getAllActiveNonBlocked(ctx)
	case SegmentNoCity:
		return s.getUsersWithoutCity(ctx)
	case SegmentInactive30d:
		return s.getInactiveForDays(ctx, 30)
	default:
		return nil, nil
	}
}

func (s *Service) getAllActiveNonBlocked(ctx context.Context) ([]int64, error) {
	ids, err := s.repo.GetActiveNonBlockedUserIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("get active non-blocked user ids: %w", err)
	}
	return ids, nil
}

func (s *Service) getUsersWithoutCity(ctx context.Context) ([]int64, error) {
	return s.repo.GetUserIDsWithoutCity(ctx)
}

func (s *Service) getInactiveForDays(ctx context.Context, days int) ([]int64, error) {
	return s.repo.GetUserIDsInactive(ctx, days)
}

// EnqueueBroadcast creates one pending broadcast task per recipient; the backend consumer will send them.
func (s *Service) EnqueueBroadcast(ctx context.Context, recipientIDs []int64, text string) error {
	return s.repo.CreateBroadcastTasks(ctx, recipientIDs, text)
}
