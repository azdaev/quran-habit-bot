package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/gin-gonic/gin"
)

// CurrentPrayerLookup resolves coordinates to the prayer most-recently-passed at `now`.
// *prayercache.PrayerCache implements this.
type CurrentPrayerLookup interface {
	CurrentPrayerAt(ctx context.Context, lat, lng float64, now time.Time) (string, error)
}

type PrayerHandler struct {
	cache    CurrentPrayerLookup
	geocoder services.Geocoder
}

func NewPrayerHandler(cache CurrentPrayerLookup, geocoder services.Geocoder) *PrayerHandler {
	return &PrayerHandler{cache: cache, geocoder: geocoder}
}

// GetCurrent handles GET /internal/v1/prayer/current?city=Moscow.
// Returns {"prayer": "<name>"} where <name> is the prayer most-recently-passed
// at the city's coordinates. Pre-dawn (before today's Fajr) returns "isha".
func (h *PrayerHandler) GetCurrent(c *gin.Context) {
	city := strings.TrimSpace(c.Query("city"))
	if city == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "city parameter is required"})
		return
	}

	coords, err := h.geocoder.GetCoordinates(c.Request.Context(), city)
	if err != nil {
		if strings.Contains(err.Error(), "city not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": "city not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "geocoding failed"})
		return
	}

	name, err := h.cache.CurrentPrayerAt(c.Request.Context(), coords.Lat, coords.Lng, time.Now().UTC())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "prayer lookup failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"prayer": name})
}
