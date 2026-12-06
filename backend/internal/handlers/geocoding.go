package handlers

import (
	"net/http"
	"strings"

	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/gin-gonic/gin"
)

type GeocodingHandler struct {
	geocodingService services.Geocoder
}

func NewGeocodingHandler(geocodingService services.Geocoder) *GeocodingHandler {
	return &GeocodingHandler{geocodingService: geocodingService}
}

// GET /internal/v1/geocoding?city=Moscow
func (h *GeocodingHandler) GetCoordinates(c *gin.Context) {
	city := strings.TrimSpace(c.Query("city"))
	if city == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "city parameter is required"})
		return
	}

	coords, err := h.geocodingService.GetCoordinates(c.Request.Context(), city)
	if err != nil {
		if strings.Contains(err.Error(), "city not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": "city not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusOK, coords)
}
