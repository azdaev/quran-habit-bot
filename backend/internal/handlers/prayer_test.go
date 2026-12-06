package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/handlers"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubLookup struct {
	prayer string
	err    error
}

func (s *stubLookup) CurrentPrayerAt(_ context.Context, _, _ float64, _ time.Time) (string, error) {
	return s.prayer, s.err
}

func newPrayerRouter(h *handlers.PrayerHandler) *gin.Engine {
	r := gin.New()
	r.GET("/prayer/current", h.GetCurrent)
	return r
}

func TestPrayerHandler_GetCurrent_OK(t *testing.T) {
	h := handlers.NewPrayerHandler(&stubLookup{prayer: "isha"}, &mockGeocoder{})
	r := newPrayerRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/prayer/current?city=london", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Prayer string `json:"prayer"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "isha", body.Prayer)
}

func TestPrayerHandler_GetCurrent_MissingCity(t *testing.T) {
	h := handlers.NewPrayerHandler(&stubLookup{}, &mockGeocoder{})
	r := newPrayerRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/prayer/current", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestPrayerHandler_GetCurrent_GeocoderCityNotFound(t *testing.T) {
	h := handlers.NewPrayerHandler(&stubLookup{prayer: "fajr"}, &mockGeocoder{err: services.ErrCityNotFound})
	r := newPrayerRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/prayer/current?city=nowhere", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestPrayerHandler_GetCurrent_LookupError(t *testing.T) {
	h := handlers.NewPrayerHandler(&stubLookup{err: errors.New("redis down")}, &mockGeocoder{})
	r := newPrayerRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/prayer/current?city=london", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
