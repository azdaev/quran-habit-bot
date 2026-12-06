package handlers

import (
	"context"
	"net/http"

	"github.com/azdaev/quran-habit-bot/backend/internal/middleware"
	"github.com/azdaev/quran-habit-bot/readingday"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StreakHandler struct {
	readingDay *readingday.Store
	db         *pgxpool.Pool
}

func NewStreakHandler(db *pgxpool.Pool) *StreakHandler {
	return &StreakHandler{readingDay: readingday.New(db), db: db}
}

// DayResponse is one local day in the week strip.
type DayResponse struct {
	Date     string `json:"date"` // YYYY-MM-DD in the user's local timezone
	Pages    int    `json:"pages"`
	Repaired bool   `json:"repaired"`
}

// StreakResponse структура ответа с информацией о серии
type StreakResponse struct {
	CurrentStreak int `json:"current_streak"`
	LongestStreak int `json:"longest_streak"`
	TotalPages    int `json:"total_pages"`
	KhatmCount    int `json:"khatm_count"`
	// Week holds the seven local days ending today, oldest first.
	Week []DayResponse `json:"week"`
	// Repairable reports whether yesterday can still be paid back today, on the
	// same terms the bot offers.
	Repairable bool `json:"repairable"`
	// RepairableStreak is the run a repair would restore. Only meaningful when
	// Repairable is true.
	RepairableStreak int `json:"repairable_streak"`
}

// GetUserStreak возвращает информацию о серии чтения пользователя
// GET /api/v1/user/streak
func (h *StreakHandler) GetUserStreak(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	// Calculate current streak using the same logic as bot
	// This query finds consecutive days of reading including today or yesterday
	currentStreak, err := h.calculateCurrentStreak(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to calculate streak"})
		return
	}

	// Calculate longest streak
	longestStreak, err := h.calculateLongestStreak(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to calculate longest streak"})
		return
	}

	// Optional badge data: a failure here must not take down working streak values.
	totalPages, err := h.readingDay.TotalPagesRead(c.Request.Context(), userID)
	if err != nil {
		totalPages = 0
	}

	// Completed read-throughs. The bot maintains this counter on confirmation;
	// the WebApp only displays it.
	var khatmCount int
	if err := h.db.QueryRow(c.Request.Context(),
		`SELECT khatm_count FROM users WHERE id = $1`, userID).Scan(&khatmCount); err != nil {
		khatmCount = 0
	}

	// Week strip and repair offer are decoration on top of the streak numbers:
	// a failure in either must not take down the values the screen is built on.
	week := make([]DayResponse, 0, 7)
	if days, err := h.readingDay.LastWeek(c.Request.Context(), userID); err == nil {
		for _, d := range days {
			week = append(week, DayResponse{
				Date:     d.Date.Format("2006-01-02"),
				Pages:    d.Pages,
				Repaired: d.Repaired,
			})
		}
	}

	repairable, err := h.readingDay.RepairableYesterday(
		c.Request.Context(), userID,
		readingday.DefaultMinStreakForRepair, readingday.DefaultRepairCooldownDays,
	)
	if err != nil {
		repairable = false
	}

	var repairableStreak int
	if repairable {
		if n, err := h.readingDay.StreakAtRisk(c.Request.Context(), userID); err == nil {
			repairableStreak = n
		}
	}

	c.JSON(http.StatusOK, StreakResponse{
		CurrentStreak:    currentStreak,
		LongestStreak:    longestStreak,
		TotalPages:       totalPages,
		KhatmCount:       khatmCount,
		Week:             week,
		Repairable:       repairable,
		RepairableStreak: repairableStreak,
	})
}

// calculateCurrentStreak calculates the current consecutive reading streak
func (h *StreakHandler) calculateCurrentStreak(ctx context.Context, userID int64) (int, error) {
	streak, err := h.readingDay.CurrentStreak(ctx, userID)
	if err != nil {
		return 0, err
	}
	return streak, nil
}

// calculateLongestStreak calculates the longest consecutive reading streak
func (h *StreakHandler) calculateLongestStreak(ctx context.Context, userID int64) (int, error) {
	longestStreak, err := h.readingDay.LongestStreak(ctx, userID)
	if err != nil {
		return 0, err
	}
	return longestStreak, nil
}
