package stats

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/azdaev/quran-habit-bot/pkg/heatmap"
	"github.com/sirupsen/logrus"
	"golang.org/x/time/rate"
)

type StatsRepository interface {
	GetReadingActivity(ctx context.Context, userID int64) (map[time.Time]int, error)
	GetReadingSummary(ctx context.Context, userID int64) (*reading.ReadingSummary, error)
	GetTotalPagesRead(ctx context.Context, userID int64) (int, error)
	GetKhatmCount(ctx context.Context, userID int64) (int, error)
}

type rateLimiterEntry struct {
	limiter  *rate.Limiter
	lastUsed time.Time
}

const maxConcurrentGenerations = 5

type Service struct {
	repo         StatsRepository
	log          *logrus.Logger
	rateLimiters map[int64]*rateLimiterEntry
	mu           sync.RWMutex
	generator    *heatmap.Generator
	workers      chan struct{}
}

func NewService(repo StatsRepository, log *logrus.Logger) (*Service, error) {
	generator, err := heatmap.NewGenerator()
	if err != nil {
		return nil, fmt.Errorf("failed to create heatmap generator: %w", err)
	}

	s := &Service{
		repo:         repo,
		log:          log,
		rateLimiters: make(map[int64]*rateLimiterEntry),
		generator:    generator,
		workers:      make(chan struct{}, maxConcurrentGenerations),
	}

	// Start cleanup goroutine
	go s.cleanupRoutine()

	return s, nil
}

func (s *Service) getRateLimiter(userID int64) *rate.Limiter {
	now := time.Now()

	s.mu.RLock()
	entry, exists := s.rateLimiters[userID]
	s.mu.RUnlock()

	if exists {
		// Update last used time
		s.mu.Lock()
		entry.lastUsed = now
		s.mu.Unlock()
		return entry.limiter
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Double-check after acquiring write lock
	if entry, exists := s.rateLimiters[userID]; exists {
		entry.lastUsed = now
		return entry.limiter
	}

	limiter := rate.NewLimiter(rate.Every(5*time.Minute), 1)
	s.rateLimiters[userID] = &rateLimiterEntry{
		limiter:  limiter,
		lastUsed: now,
	}
	return limiter
}

// cleanupRoutine periodically removes unused rate limiters to prevent memory leaks
func (s *Service) cleanupRoutine() {
	ticker := time.NewTicker(10 * time.Minute) // Clean every 10 minutes
	defer ticker.Stop()

	for range ticker.C {
		s.cleanupUnusedLimiters()
	}
}

// cleanupUnusedLimiters removes rate limiters not used in the last 2 hours
func (s *Service) cleanupUnusedLimiters() {
	cutoff := time.Now().Add(-2 * time.Hour)

	s.mu.Lock()
	defer s.mu.Unlock()

	var toDelete []int64
	for userID, entry := range s.rateLimiters {
		if entry.lastUsed.Before(cutoff) {
			toDelete = append(toDelete, userID)
		}
	}

	for _, userID := range toDelete {
		delete(s.rateLimiters, userID)
	}

	if len(toDelete) > 0 {
		s.log.Debugf("Cleaned up %d unused rate limiters", len(toDelete))
	}
}

func (s *Service) IsRateLimited(userID int64) bool {
	limiter := s.getRateLimiter(userID)
	return !limiter.Allow()
}

// GenerateActivityHeatmap renders the 30-day card and also returns the numbers
// on it, so the caller can repeat them as text in the caption.
func (s *Service) GenerateActivityHeatmap(ctx context.Context, userID int64, language string, pagesPerPrayer int) ([]byte, heatmap.SummaryStats, error) {
	activityData, err := s.repo.GetReadingActivity(ctx, userID)
	if err != nil {
		return nil, heatmap.SummaryStats{}, fmt.Errorf("get reading activity: %w", err)
	}

	summary, err := s.repo.GetReadingSummary(ctx, userID)
	if err != nil {
		s.log.Warnf("Failed to get reading summary for user %d: %v", userID, err)
		summary = &reading.ReadingSummary{}
	}

	totalAllTime, err := s.repo.GetTotalPagesRead(ctx, userID)
	if err != nil {
		s.log.Warnf("Failed to get total pages read for user %d: %v", userID, err)
		totalAllTime = 0
	}

	khatmCount, err := s.repo.GetKhatmCount(ctx, userID)
	if err != nil {
		s.log.Warnf("Failed to get khatm count for user %d: %v", userID, err)
		khatmCount = 0
	}

	// Limit concurrent image generations to avoid memory spikes
	select {
	case s.workers <- struct{}{}:
		defer func() { <-s.workers }()
	case <-ctx.Done():
		return nil, heatmap.SummaryStats{}, ctx.Err()
	}

	summaryStats := computeSummaryStats(activityData, summary.CurrentStreak)
	summaryStats.TotalAllTime = totalAllTime
	summaryStats.KhatmCount = khatmCount

	config := s.getHeatmapConfig(language, pagesPerPrayer)
	imageData, err := s.generator.GenerateActivityHeatmap(activityData, config, summaryStats)
	if err != nil {
		return nil, heatmap.SummaryStats{}, fmt.Errorf("generate heatmap: %w", err)
	}

	return imageData, summaryStats, nil
}

func computeSummaryStats(activityData map[time.Time]int, streak int) heatmap.SummaryStats {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	totalDays := 30

	var totalPages, bestDay, activeDays, prevPages int
	for i := range totalDays {
		pages := activityData[today.AddDate(0, 0, -(totalDays-1-i))]
		totalPages += pages
		if pages > bestDay {
			bestDay = pages
		}
		if pages > 0 {
			activeDays++
		}
		// The 30 days immediately before the current window feed the delta, read
		// from the same activity map so both windows bucket days identically.
		prevPages += activityData[today.AddDate(0, 0, -(2*totalDays-1-i))]
	}

	avgPerDay := float64(totalPages) / float64(totalDays)
	prevAvg := float64(prevPages) / float64(totalDays)

	return heatmap.SummaryStats{
		TotalPages:      totalPages,
		AvgPerDay:       avgPerDay,
		BestDay:         bestDay,
		ActiveDays:      activeDays,
		TotalDays:       totalDays,
		Streak:          streak,
		TotalPagesDelta: totalPages - prevPages,
		AvgPerDayDelta:  avgPerDay - prevAvg,
	}
}

func (s *Service) getHeatmapConfig(language string, pagesPerPrayer int) heatmap.HeatmapConfig {
	dailyGoal := pagesPerPrayer * 5
	if dailyGoal <= 0 {
		dailyGoal = 5
	}

	switch language {
	case "uz":
		return heatmap.HeatmapConfig{
			TitleLine:    "Oxirgi 30 kun",
			Months:       []string{"yanvar", "fevral", "mart", "aprel", "may", "iyun", "iyul", "avgust", "sentabr", "oktabr", "noyabr", "dekabr"},
			WeekDays:     []string{"Du", "Se", "Ch", "Pa", "Ju", "Sh", "Ya"},
			DailyGoal:    dailyGoal,
			PagesUnit:    "bet",
			TotalLabel:   "bet",
			PerDayLabel:  "kuniga",
			StreakLabel:  "kun ketma-ket",
			KhatmLabel:   "Xatm",
			AllTimeLabel: "%d %s — jami",
		}
	case "en":
		return heatmap.HeatmapConfig{
			TitleLine:    "Last 30 days",
			Months:       []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
			WeekDays:     []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
			DailyGoal:    dailyGoal,
			PagesUnit:    "pg",
			TotalLabel:   "pages",
			PerDayLabel:  "per day",
			StreakLabel:  "day streak",
			KhatmLabel:   "Khatm",
			AllTimeLabel: "%d %s all-time",
		}
	}

	return heatmap.HeatmapConfig{
		TitleLine:    "Последние 30 дней",
		Months:       []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"},
		WeekDays:     []string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"},
		DailyGoal:    dailyGoal,
		PagesUnit:    "стр",
		TotalLabel:   "страницы",
		PerDayLabel:  "в день",
		StreakLabel:  "дней подряд",
		KhatmLabel:   "Хатм",
		AllTimeLabel: "%d %s за всё время",
	}
}
