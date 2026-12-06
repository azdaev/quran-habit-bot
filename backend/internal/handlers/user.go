package handlers

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/azdaev/quran-habit-bot/backend/internal/middleware"
	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// UserHandler handles user-related HTTP requests.
type UserHandler struct {
	store            UserStore
	geocodingService services.Geocoder
	taskManager      TaskManager
	log              *logrus.Logger
}

// NewUserHandler creates a UserHandler with injected dependencies.
func NewUserHandler(store UserStore, taskManager TaskManager, geocodingService services.Geocoder, log *logrus.Logger) *UserHandler {
	return &UserHandler{
		store:            store,
		geocodingService: geocodingService,
		taskManager:      taskManager,
		log:              log,
	}
}

// validateCity validates and normalises a city name, then resolves it via geocoding.
// The geocoding lookup populates the cities table as a side effect.
func (h *UserHandler) validateCity(c *gin.Context, city string) (string, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		return "", &validationError{"city cannot be empty"}
	}
	if len(city) < 2 || len(city) > 100 {
		return "", &validationError{"city name must be between 2 and 100 characters"}
	}
	validCityRegex := regexp.MustCompile(`^[a-zA-Zа-яА-Я\s\-'\.]+$`)
	if !validCityRegex.MatchString(city) {
		return "", &validationError{"city name contains invalid characters"}
	}

	normalizedCity := strings.ToLower(city)
	if _, err := h.geocodingService.GetCoordinates(c.Request.Context(), normalizedCity); err != nil {
		return "", &validationError{"city not found"}
	}
	return normalizedCity, nil
}

// validationError is a sentinel type so callers can distinguish user-facing errors
// from internal errors without inspecting error strings.
type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }

// capitalizeCityForDisplay title-cases a stored (lowercase) city name for display.
// Handles multi-word names ("new york" → "New York") and hyphenated names
// ("saint-petersburg" → "Saint-Petersburg").
func capitalizeCityForDisplay(city string) string {
	if city == "" {
		return ""
	}
	capitalizeWord := func(word string) string {
		if word == "" {
			return ""
		}
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		return string(runes)
	}
	// Split on spaces first, then capitalize each hyphen-separated segment.
	words := strings.Fields(city)
	for i, word := range words {
		parts := strings.Split(word, "-")
		for j, part := range parts {
			parts[j] = capitalizeWord(part)
		}
		words[i] = strings.Join(parts, "-")
	}
	return strings.Join(words, " ")
}

// GetSettings returns the authenticated user's settings.
func (h *UserHandler) GetSettings(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	user, err := h.store.GetUser(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	c.JSON(http.StatusOK, models.UserSettingsResponse{
		ID:                 user.ID,
		City:               capitalizeCityForDisplay(user.City),
		LastPage:           user.LastPage,
		PagesPerPrayer:     user.PagesPerPrayer,
		Language:           user.Language,
		IsActive:           user.IsActive,
		EnabledPrayers:     models.MaskToPrayerNames(user.EnabledPrayersMask),
		EnabledPrayersMask: user.EnabledPrayersMask,
		Theme:              user.Theme,
	})
}

// UpdateCity updates the authenticated user's city.
func (h *UserHandler) UpdateCity(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateCityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	normalizedCity, err := h.validateCity(c, req.City)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdateCity(c.Request.Context(), userID, normalizedCity); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update city"})
		return
	}

	if err := h.taskManager.RecreateUserTasks(c.Request.Context(), userID); err != nil {
		h.log.Errorf("Failed to recreate user tasks for user %d: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reschedule prayer tasks"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "City updated successfully",
		"city":    capitalizeCityForDisplay(normalizedCity),
	})
}

// UpdateLanguage updates the authenticated user's language.
func (h *UserHandler) UpdateLanguage(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateLanguageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdateLanguage(c.Request.Context(), userID, req.Language); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update language"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Language updated successfully", "language": req.Language})
}

// UpdatePagesPerPrayer updates the authenticated user's pages-per-prayer setting.
func (h *UserHandler) UpdatePagesPerPrayer(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdatePagesPerPrayerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdatePagesPerPrayer(c.Request.Context(), userID, req.PagesPerPrayer); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update pages per prayer"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":          "Pages per prayer updated successfully",
		"pages_per_prayer": req.PagesPerPrayer,
	})
}

// UpdateActive toggles the authenticated user's notification status.
func (h *UserHandler) UpdateActive(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateActiveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdateActive(c.Request.Context(), userID, req.IsActive); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update active status"})
		return
	}

	if req.IsActive {
		if err := h.taskManager.RecreateUserTasks(c.Request.Context(), userID); err != nil {
			h.log.Errorf("Failed to recreate user tasks for user %d: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reschedule prayer tasks"})
			return
		}
	} else {
		if err := h.taskManager.DeleteUserPendingTasks(c.Request.Context(), userID); err != nil {
			h.log.Errorf("Failed to delete user tasks for user %d: %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to cancel pending tasks"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "Active status updated successfully", "is_active": req.IsActive})
}

// UpdateLastPage updates the authenticated user's current page.
func (h *UserHandler) UpdateLastPage(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateLastPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdateLastPage(c.Request.Context(), userID, req.LastPage); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update last page"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Last page updated successfully", "last_page": req.LastPage})
}

// UpdateEnabledPrayers updates the authenticated user's enabled prayer bitmask.
func (h *UserHandler) UpdateEnabledPrayers(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateEnabledPrayersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !models.ValidatePrayerNames(req.EnabledPrayers) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid prayer names provided"})
		return
	}

	mask := models.PrayerNamesToMask(req.EnabledPrayers)
	if err := h.store.UpdateEnabledPrayers(c.Request.Context(), userID, mask); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update enabled prayers"})
		return
	}

	if err := h.taskManager.RecreateUserTasks(c.Request.Context(), userID); err != nil {
		h.log.Errorf("Failed to recreate user tasks for user %d: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to reschedule prayer tasks"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":         "Enabled prayers updated successfully",
		"enabled_prayers": req.EnabledPrayers,
	})
}

// UpdateTheme updates the authenticated user's mushaf theme preference.
func (h *UserHandler) UpdateTheme(c *gin.Context) {
	userID, exists := middleware.GetUserID(c)
	if !exists {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user ID from context"})
		return
	}

	var req models.UpdateThemeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.store.UpdateTheme(c.Request.Context(), userID, req.Theme); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update theme"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Theme updated successfully", "theme": req.Theme})
}
