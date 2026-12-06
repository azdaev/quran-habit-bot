package reading

import (
	"context"
	"fmt"
	"sort"

	"github.com/azdaev/quran-habit-bot/internal/model"
)

type UserRepository interface {
	GetUserByID(ctx context.Context, id int64) (*model.User, error)
	UpdateUserLastPage(ctx context.Context, id int64, lastPage int) error
	UpdateUserPagesPerPrayer(ctx context.Context, id int64, pagesPerPrayer int) error
	IncrementLastPage(ctx context.Context, id int64) error
	IncrementLastPageBy(ctx context.Context, id int64, n int) (newLastPage int, khatmCompleted bool, err error)
	TrackReading(ctx context.Context, userID int64, pagesReceived int, pagesRead int) error
	GetTotalPagesRead(ctx context.Context, userID int64) (int, error)
	GetUserStreak(ctx context.Context, userID int64) (int, error)
	GetTodayReadCount(ctx context.Context, userID int64) (int, error)
	GetTodayPagesRead(ctx context.Context, userID int64) (int, error)
	GetWeeklyPagesRead(ctx context.Context, userID int64) (int, error)
	RepairableYesterday(ctx context.Context, userID int64) (bool, error)
	RecordStreakRepair(ctx context.Context, userID int64) (bool, error)
}

type Service struct {
	userRepo UserRepository
}

type ReadingSummary struct {
	CurrentStreak   int
	TodayReadCount  int
	TodayPagesRead  int
	WeeklyPagesRead int
}

func NewService(userRepo UserRepository) *Service {
	return &Service{
		userRepo: userRepo,
	}
}

func (s *Service) ValidatePageNumber(page int) error {
	if page < MinPageNumber || page > MaxPageNumber {
		return fmt.Errorf("page number %d is out of range [%d-%d]", page, MinPageNumber, MaxPageNumber)
	}
	return nil
}

func (s *Service) ValidatePagesPerPrayer(pages int) error {
	if pages < MinPagesPerPrayer || pages > MaxPagesPerPrayer {
		return fmt.Errorf("pages per prayer %d is out of range [%d-%d]", pages, MinPagesPerPrayer, MaxPagesPerPrayer)
	}
	return nil
}

func (s *Service) SetCurrentPage(ctx context.Context, userID int64, page int) error {
	if err := s.ValidatePageNumber(page); err != nil {
		return err
	}
	return s.userRepo.UpdateUserLastPage(ctx, userID, page)
}

func (s *Service) SetPagesPerPrayer(ctx context.Context, userID int64, pages int) error {
	if err := s.ValidatePagesPerPrayer(pages); err != nil {
		return err
	}
	return s.userRepo.UpdateUserPagesPerPrayer(ctx, userID, pages)
}

func (s *Service) GetPagesToRead(user *model.User) []int {
	var pages []int
	endPage := min(user.LastPage+user.PagesPerPrayer-1, TotalQuranPages)
	for i := user.LastPage; i <= endPage; i++ {
		pages = append(pages, i)
	}
	return pages
}

func (s *Service) CalculateDaysToComplete(user *model.User) int {
	if user.PagesPerPrayer == 0 {
		return 0
	}

	remainingPages := TotalQuranPages - user.LastPage + 1
	daysToComplete := int(float64(remainingPages) / (float64(user.PagesPerPrayer) * PrayersPerDay))
	if daysToComplete < 1 {
		daysToComplete = 1
	}
	return daysToComplete
}

func (s *Service) GetRemainingPages(user *model.User) int {
	return TotalQuranPages - user.LastPage + 1
}

// CircleEnd describes what a confirmed reading did to the user's pass through
// the mushaf: nothing, closed a partial pass, or completed a real khatm.
type CircleEnd int

const (
	// CircleNone — the position advanced without reaching the last page.
	CircleNone CircleEnd = iota
	// CirclePartial — the position wrapped back to page 1, but fewer than a
	// full Quran's worth of pages were confirmed during the pass. Happens to
	// everyone who started mid-mushaf, so it is not a khatm.
	CirclePartial
	// CircleKhatm — wrapped with a full Quran of confirmed pages behind it.
	CircleKhatm
)

// ConfirmReading tracks a reading session and returns the new LastPage together
// with what it did to the user's current pass through the mushaf.
func (s *Service) ConfirmReading(ctx context.Context, userID int64, pagesRead int) (int, CircleEnd, error) {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return 0, CircleNone, fmt.Errorf("get user: %w", err)
	}

	// Capture the position before the write: the repository advances it, and a
	// wrap is only detectable against where the user stood beforehand.
	prevLastPage := user.LastPage
	pagesReceived := user.PagesPerPrayer

	if err := s.userRepo.TrackReading(ctx, userID, pagesReceived, pagesRead); err != nil {
		return 0, CircleNone, fmt.Errorf("track reading: %w", err)
	}

	newLastPage, khatmCompleted, err := s.userRepo.IncrementLastPageBy(ctx, userID, pagesRead)
	if err != nil {
		return 0, CircleNone, fmt.Errorf("increment last page: %w", err)
	}

	circle := CircleNone
	switch {
	case khatmCompleted:
		circle = CircleKhatm
	case prevLastPage+pagesRead > TotalQuranPages:
		circle = CirclePartial
	}

	return newLastPage, circle, nil
}

// DailyNorm is what a full day of reading looks like for this user: their
// per-prayer pages across every prayer they have enabled.
func DailyNorm(user *model.User) int {
	norm := user.PagesPerPrayer * len(user.GetEnabledPrayers())
	if norm < 1 {
		// No prayers enabled: fall back to one prayer's worth so the repair
		// bar never collapses to zero and hands out free rescues.
		norm = user.PagesPerPrayer
	}
	if norm < 1 {
		norm = 1
	}
	return norm
}

// RepairPagesRemaining returns how many more pages the user must read today to
// pay yesterday back, or 0 when there is nothing to offer. The prompt repeats on
// every reading reminder, so it has to count down rather than restate the full
// price to someone who already read half of it.
func (s *Service) RepairPagesRemaining(ctx context.Context, user *model.User) (int, error) {
	repairable, err := s.userRepo.RepairableYesterday(ctx, user.ID)
	if err != nil {
		return 0, fmt.Errorf("check repairable: %w", err)
	}
	if !repairable {
		return 0, nil
	}

	todayPages, err := s.userRepo.GetTodayPagesRead(ctx, user.ID)
	if err != nil {
		return 0, fmt.Errorf("get today pages: %w", err)
	}

	remaining := 2*DailyNorm(user) - todayPages
	if remaining < 0 {
		remaining = 0
	}
	return remaining, nil
}

// TryRepairStreak pays back yesterday if the user has read twice their daily
// norm today. The debt is settled by the deed, not by accepting an offer, so
// nothing has to be remembered between messages or across a restart.
func (s *Service) TryRepairStreak(ctx context.Context, user *model.User) (bool, error) {
	repairable, err := s.userRepo.RepairableYesterday(ctx, user.ID)
	if err != nil {
		return false, fmt.Errorf("check repairable: %w", err)
	}
	if !repairable {
		return false, nil
	}

	todayPages, err := s.userRepo.GetTodayPagesRead(ctx, user.ID)
	if err != nil {
		return false, fmt.Errorf("get today pages: %w", err)
	}
	if todayPages < 2*DailyNorm(user) {
		return false, nil
	}

	return s.userRepo.RecordStreakRepair(ctx, user.ID)
}

func (s *Service) IsUserConfigured(user *model.User) (bool, string) {
	if user.PagesPerPrayer == 0 {
		return false, "pages_per_prayer_not_set"
	}
	if user.LastPage == 0 {
		return false, "current_page_not_set"
	}
	return true, ""
}

// GetPagesToNextSurah returns the number of pages until the next Surah starts
// Returns 0 if on the last Surah or if next Surah starts on next page
func (s *Service) GetPagesToNextSurah(currentPage int) int {
	// Find the next Surah that starts after the current page
	for surahNum := 1; surahNum <= 114; surahNum++ {
		surahStartPage := SurahStartPages[surahNum]
		if surahStartPage > currentPage {
			return surahStartPage - currentPage
		}
	}
	// Already on or past the last Surah
	return 0
}

// GetPagesToNextJuz returns the number of pages until the next Juz starts
// Returns 0 if on the last Juz or if next Juz starts on next page
func (s *Service) GetPagesToNextJuz(currentPage int) int {
	// Find the next Juz that starts after the current page
	for juzNum := 1; juzNum <= 30; juzNum++ {
		juzStartPage := JuzStartPages[juzNum]
		if juzStartPage > currentPage {
			return juzStartPage - currentPage
		}
	}
	// Already on or past the last Juz
	return 0
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// GetUserStreak returns the current reading streak for a user
func (s *Service) GetUserStreak(ctx context.Context, userID int64) (int, error) {
	return s.userRepo.GetUserStreak(ctx, userID)
}

// GetTodayReadCount returns the number of confirmed reads today with pages_read > 0
func (s *Service) GetTodayReadCount(ctx context.Context, userID int64) (int, error) {
	return s.userRepo.GetTodayReadCount(ctx, userID)
}

// GetTodayPagesRead returns total pages read today
func (s *Service) GetTodayPagesRead(ctx context.Context, userID int64) (int, error) {
	return s.userRepo.GetTodayPagesRead(ctx, userID)
}

// GetWeeklyPagesRead returns total pages read this week
func (s *Service) GetWeeklyPagesRead(ctx context.Context, userID int64) (int, error) {
	return s.userRepo.GetWeeklyPagesRead(ctx, userID)
}

// GetReadingSummary returns the local-day reading facts that the UI needs
// together, so callers can ask one question instead of four separate ones.
func (s *Service) GetReadingSummary(ctx context.Context, userID int64) (*ReadingSummary, error) {
	streak, err := s.userRepo.GetUserStreak(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user streak: %w", err)
	}

	todayReadCount, err := s.userRepo.GetTodayReadCount(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get today read count: %w", err)
	}

	todayPagesRead, err := s.userRepo.GetTodayPagesRead(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get today pages read: %w", err)
	}

	weeklyPagesRead, err := s.userRepo.GetWeeklyPagesRead(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get weekly pages read: %w", err)
	}

	return &ReadingSummary{
		CurrentStreak:   streak,
		TodayReadCount:  todayReadCount,
		TodayPagesRead:  todayPagesRead,
		WeeklyPagesRead: weeklyPagesRead,
	}, nil
}

// GetSurahForPage returns the surah number and name for a given page.
// Pass "" for language to get the English name.
func (s *Service) GetSurahForPage(page int, language string) (int, string) {
	surahNum := 1
	for num := 1; num <= 114; num++ {
		if SurahStartPages[num] <= page {
			surahNum = num
		} else {
			break
		}
	}
	return surahNum, localizedSurahName(surahNum, language)
}

// GetJuzForPage returns the juz number for a given page
func (s *Service) GetJuzForPage(page int) int {
	juzNum := 1
	for num := 1; num <= 30; num++ {
		if JuzStartPages[num] <= page {
			juzNum = num
		} else {
			break
		}
	}
	return juzNum
}

// FormatPageContext returns a formatted string like "📖 Pages 145-146 · Surah Al-An'am · Juz 7"
// juzLabel should be pre-formatted via the localization service (e.g. "Juz 7", "Джуз 7", "7-juz").
func (s *Service) FormatPageContext(pages []int, language string, juzLabel string) string {
	if len(pages) == 0 {
		return ""
	}

	// Copy to avoid mutating the caller's slice
	sorted := make([]int, len(pages))
	copy(sorted, pages)
	sort.Ints(sorted)
	firstPage := sorted[0]
	lastPage := sorted[len(sorted)-1]
	_, surahName := s.GetSurahForPage(firstPage, language)

	var pagesStr, surahPrefix string
	switch language {
	case "ru":
		surahPrefix = "Сура "
		if len(pages) == 1 {
			pagesStr = fmt.Sprintf("%d", firstPage)
		} else {
			pagesStr = fmt.Sprintf("%d-%d", firstPage, lastPage)
		}
	case "uz":
		surahPrefix = "Sura "
		if len(pages) == 1 {
			pagesStr = fmt.Sprintf("%d", firstPage)
		} else {
			pagesStr = fmt.Sprintf("%d-%d", firstPage, lastPage)
		}
	default:
		surahPrefix = "Surah "
		if len(pages) == 1 {
			pagesStr = fmt.Sprintf("%d", firstPage)
		} else {
			pagesStr = fmt.Sprintf("%d-%d", firstPage, lastPage)
		}
	}

	return fmt.Sprintf("%s · %s%s · %s", pagesStr, surahPrefix, surahName, juzLabel)
}

// CheckSurahMilestone returns surah info if page is exactly a surah start, else 0, "".
// Pass "" for language to get the English name.
func (s *Service) CheckSurahMilestone(page int, language string) (int, string) {
	for num := 1; num <= 114; num++ {
		if SurahStartPages[num] == page {
			return num, localizedSurahName(num, language)
		}
	}
	return 0, ""
}

// CheckJuzMilestone returns juz number if page is exactly a juz start, else 0
func (s *Service) CheckJuzMilestone(page int) int {
	for num := 1; num <= 30; num++ {
		if JuzStartPages[num] == page {
			return num
		}
	}
	return 0
}

// GetNextMilestone returns the closest milestone (surah or juz) and pages remaining, localized
func (s *Service) GetNextMilestone(currentPage int, language string) (string, int) {
	nextSurahPages := s.GetPagesToNextSurah(currentPage)
	nextJuzPages := s.GetPagesToNextJuz(currentPage)

	if nextSurahPages == 0 && nextJuzPages == 0 {
		return "", 0
	}

	// Find next surah name
	var nextSurahName string
	for num := 1; num <= 114; num++ {
		if SurahStartPages[num] > currentPage {
			nextSurahName = localizedSurahName(num, language)
			break
		}
	}

	// Find next juz number
	var nextJuzNum int
	for num := 1; num <= 30; num++ {
		if JuzStartPages[num] > currentPage {
			nextJuzNum = num
			break
		}
	}

	// Return whichever is closer, with localized label
	if nextSurahPages > 0 && (nextJuzPages == 0 || nextSurahPages <= nextJuzPages) {
		var label string
		switch language {
		case "ru":
			label = fmt.Sprintf("Сура %s", nextSurahName)
		case "uz":
			label = fmt.Sprintf("%s surasi", nextSurahName)
		default:
			label = fmt.Sprintf("Surah %s", nextSurahName)
		}
		return label, nextSurahPages
	}
	if nextJuzPages > 0 {
		var label string
		switch language {
		case "ru":
			label = fmt.Sprintf("Джуз %d", nextJuzNum)
		case "uz":
			label = fmt.Sprintf("%d-juz", nextJuzNum)
		default:
			label = fmt.Sprintf("Juz %d", nextJuzNum)
		}
		return label, nextJuzPages
	}
	return "", 0
}
