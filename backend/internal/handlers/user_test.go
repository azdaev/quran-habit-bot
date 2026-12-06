package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/handlers"
	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// --- mocks ---

type updateCityCall struct {
	userID int64
	city   string
}
type updateLangCall struct {
	userID int64
	lang   string
}
type updatePagesCall struct {
	userID int64
	pages  int
}
type updateActiveCall struct {
	userID int64
	active bool
}
type updateLastPageCall struct {
	userID int64
	page   int
}
type updatePrayersCall struct {
	userID int64
	mask   int
}
type updateThemeCall struct {
	userID int64
	theme  string
}

type mockUserStore struct {
	user       *models.User
	getUserErr error

	updateCityErr     error
	updateLangErr     error
	updatePagesErr    error
	updateActiveErr   error
	updateLastPageErr error
	updatePrayersErr  error
	updateThemeErr    error

	cityCalls     []updateCityCall
	langCalls     []updateLangCall
	pagesCalls    []updatePagesCall
	activeCalls   []updateActiveCall
	lastPageCalls []updateLastPageCall
	prayersCalls  []updatePrayersCall
	themeCalls    []updateThemeCall
}

func (m *mockUserStore) GetUser(_ context.Context, _ int64) (*models.User, error) {
	return m.user, m.getUserErr
}
func (m *mockUserStore) UpdateCity(_ context.Context, userID int64, city string) error {
	m.cityCalls = append(m.cityCalls, updateCityCall{userID, city})
	return m.updateCityErr
}
func (m *mockUserStore) UpdateLanguage(_ context.Context, userID int64, lang string) error {
	m.langCalls = append(m.langCalls, updateLangCall{userID, lang})
	return m.updateLangErr
}
func (m *mockUserStore) UpdatePagesPerPrayer(_ context.Context, userID int64, pages int) error {
	m.pagesCalls = append(m.pagesCalls, updatePagesCall{userID, pages})
	return m.updatePagesErr
}
func (m *mockUserStore) UpdateActive(_ context.Context, userID int64, active bool) error {
	m.activeCalls = append(m.activeCalls, updateActiveCall{userID, active})
	return m.updateActiveErr
}
func (m *mockUserStore) UpdateLastPage(_ context.Context, userID int64, page int) error {
	m.lastPageCalls = append(m.lastPageCalls, updateLastPageCall{userID, page})
	return m.updateLastPageErr
}
func (m *mockUserStore) UpdateEnabledPrayers(_ context.Context, userID int64, mask int) error {
	m.prayersCalls = append(m.prayersCalls, updatePrayersCall{userID, mask})
	return m.updatePrayersErr
}
func (m *mockUserStore) UpdateTheme(_ context.Context, userID int64, theme string) error {
	m.themeCalls = append(m.themeCalls, updateThemeCall{userID, theme})
	return m.updateThemeErr
}

type mockTaskManager struct {
	recreateCalls []int64
	deleteCalls   []int64
	recreateErr   error
	deleteErr     error
}

func (m *mockTaskManager) RecreateUserTasks(_ context.Context, userID int64) error {
	m.recreateCalls = append(m.recreateCalls, userID)
	return m.recreateErr
}
func (m *mockTaskManager) DeleteUserPendingTasks(_ context.Context, userID int64) error {
	m.deleteCalls = append(m.deleteCalls, userID)
	return m.deleteErr
}
func (m *mockTaskManager) CreateTodayTasks(_ context.Context) (map[string][]*models.User, error) {
	return nil, nil
}

type mockGeocoder struct{ err error }

func (m *mockGeocoder) GetCoordinates(_ context.Context, _ string) (*services.Coordinates, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &services.Coordinates{Lat: 51.5, Lng: -0.1}, nil
}

// newTestRouter builds a gin engine that bypasses Telegram auth and injects userID=1001.
func newTestRouter(h *handlers.UserHandler) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", int64(1001))
		c.Next()
	})
	r.GET("/settings", h.GetSettings)
	r.PUT("/city", h.UpdateCity)
	r.PUT("/language", h.UpdateLanguage)
	r.PUT("/pages-per-prayer", h.UpdatePagesPerPrayer)
	r.PUT("/active", h.UpdateActive)
	r.PUT("/last-page", h.UpdateLastPage)
	r.PUT("/enabled-prayers", h.UpdateEnabledPrayers)
	r.PUT("/theme", h.UpdateTheme)
	return r
}

func defaultUser() *models.User {
	t := time.Now()
	return &models.User{
		ID: 1001, City: "london", LastPage: 100,
		PagesPerPrayer: 2, Language: "en", IsActive: true,
		EnabledPrayersMask: models.PrayerMaskMaghrib,
		CreatedAt:          t, UpdatedAt: t, Theme: "auto",
	}
}

func testLog() *logrus.Logger {
	l := logrus.New()
	l.SetLevel(logrus.ErrorLevel)
	return l
}

func jsonBody(t *testing.T, v any) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return bytes.NewBuffer(b)
}

func newHandler(store handlers.UserStore, tm handlers.TaskManager, geo services.Geocoder) *handlers.UserHandler {
	return handlers.NewUserHandler(store, tm, geo, testLog())
}

// --- GetSettings ---

func TestGetSettings_Success(t *testing.T) {
	store := &mockUserStore{user: defaultUser()}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/settings", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	var resp models.UserSettingsResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(1001), resp.ID)
	assert.Equal(t, "London", resp.City, "city should be capitalised for display")
	assert.Equal(t, "auto", resp.Theme)
}

func TestGetSettings_UserNotFound(t *testing.T) {
	store := &mockUserStore{getUserErr: errors.New("not found")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/settings", nil))

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// --- UpdateCity ---

func TestUpdateCity_StoresNormalisedLowercase(t *testing.T) {
	store := &mockUserStore{user: defaultUser()}
	tm := &mockTaskManager{}
	r := newTestRouter(newHandler(store, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": "London"})))

	assert.Equal(t, http.StatusOK, w.Code)
	require.Len(t, store.cityCalls, 1)
	assert.Equal(t, int64(1001), store.cityCalls[0].userID)
	assert.Equal(t, "london", store.cityCalls[0].city, "city must be lowercased before storing")
	assert.Len(t, tm.recreateCalls, 1)
}

func TestUpdateCity_EmptyCity_Returns400(t *testing.T) {
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": ""})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateCity_InvalidChars_Returns400(t *testing.T) {
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": "London123"})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateCity_GeocodingFails_Returns400(t *testing.T) {
	geo := &mockGeocoder{err: errors.New("city not found")}
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, geo))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": "UnknownPlace"})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateCity_StoreError_Returns500(t *testing.T) {
	store := &mockUserStore{user: defaultUser(), updateCityErr: errors.New("db down")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": "Berlin"})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUpdateCity_TaskError_Returns500(t *testing.T) {
	store := &mockUserStore{user: defaultUser()}
	tm := &mockTaskManager{recreateErr: errors.New("scheduler down")}
	r := newTestRouter(newHandler(store, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/city",
		jsonBody(t, map[string]string{"city": "Berlin"})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- UpdateLanguage ---

func TestUpdateLanguage_StoresCorrectValue(t *testing.T) {
	store := &mockUserStore{}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/language",
		jsonBody(t, map[string]string{"language": "ru"})))

	assert.Equal(t, http.StatusOK, w.Code)
	require.Len(t, store.langCalls, 1)
	assert.Equal(t, "ru", store.langCalls[0].lang)
}

func TestUpdateLanguage_Invalid_Returns400(t *testing.T) {
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/language",
		jsonBody(t, map[string]string{"language": "fr"})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateLanguage_StoreError_Returns500(t *testing.T) {
	store := &mockUserStore{updateLangErr: errors.New("db down")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/language",
		jsonBody(t, map[string]string{"language": "en"})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- UpdateActive ---

func TestUpdateActive_Deactivate_DeletesTasks(t *testing.T) {
	tm := &mockTaskManager{}
	r := newTestRouter(newHandler(&mockUserStore{}, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/active",
		jsonBody(t, map[string]bool{"is_active": false})))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Len(t, tm.deleteCalls, 1)
	assert.Empty(t, tm.recreateCalls)
}

func TestUpdateActive_Activate_RecreatesTasks(t *testing.T) {
	tm := &mockTaskManager{}
	r := newTestRouter(newHandler(&mockUserStore{}, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/active",
		jsonBody(t, map[string]bool{"is_active": true})))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Len(t, tm.recreateCalls, 1)
	assert.Empty(t, tm.deleteCalls)
}

func TestUpdateActive_StoreError_Returns500(t *testing.T) {
	store := &mockUserStore{updateActiveErr: errors.New("db down")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/active",
		jsonBody(t, map[string]bool{"is_active": true})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUpdateActive_Activate_TaskError_Returns500(t *testing.T) {
	tm := &mockTaskManager{recreateErr: errors.New("scheduler down")}
	r := newTestRouter(newHandler(&mockUserStore{}, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/active",
		jsonBody(t, map[string]bool{"is_active": true})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUpdateActive_Deactivate_TaskError_Returns500(t *testing.T) {
	tm := &mockTaskManager{deleteErr: errors.New("scheduler down")}
	r := newTestRouter(newHandler(&mockUserStore{}, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/active",
		jsonBody(t, map[string]bool{"is_active": false})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- UpdateEnabledPrayers ---

func TestUpdateEnabledPrayers_StoresCorrectMask(t *testing.T) {
	store := &mockUserStore{}
	tm := &mockTaskManager{}
	r := newTestRouter(newHandler(store, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/enabled-prayers",
		jsonBody(t, map[string][]string{"enabled_prayers": {"fajr", "maghrib"}})))

	assert.Equal(t, http.StatusOK, w.Code)
	require.Len(t, store.prayersCalls, 1)
	wantMask := models.PrayerMaskFajr | models.PrayerMaskMaghrib
	assert.Equal(t, wantMask, store.prayersCalls[0].mask, "mask must match fajr|maghrib bits")
	assert.Len(t, tm.recreateCalls, 1)
}

func TestUpdateEnabledPrayers_InvalidName_Returns400(t *testing.T) {
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/enabled-prayers",
		jsonBody(t, map[string][]string{"enabled_prayers": {"jumua"}})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateEnabledPrayers_StoreError_Returns500(t *testing.T) {
	store := &mockUserStore{updatePrayersErr: errors.New("db down")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/enabled-prayers",
		jsonBody(t, map[string][]string{"enabled_prayers": {"fajr"}})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestUpdateEnabledPrayers_TaskError_Returns500(t *testing.T) {
	tm := &mockTaskManager{recreateErr: errors.New("scheduler down")}
	r := newTestRouter(newHandler(&mockUserStore{}, tm, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/enabled-prayers",
		jsonBody(t, map[string][]string{"enabled_prayers": {"maghrib"}})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- UpdateTheme ---

func TestUpdateTheme_StoresCorrectValue(t *testing.T) {
	store := &mockUserStore{}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/theme",
		jsonBody(t, map[string]string{"theme": "dark"})))

	assert.Equal(t, http.StatusOK, w.Code)
	require.Len(t, store.themeCalls, 1)
	assert.Equal(t, "dark", store.themeCalls[0].theme)
}

func TestUpdateTheme_Invalid_Returns400(t *testing.T) {
	r := newTestRouter(newHandler(&mockUserStore{}, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/theme",
		jsonBody(t, map[string]string{"theme": "sepia"})))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateTheme_StoreError_Returns500(t *testing.T) {
	store := &mockUserStore{updateThemeErr: errors.New("db down")}
	r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/theme",
		jsonBody(t, map[string]string{"theme": "light"})))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- capitalizeCityForDisplay ---

func TestCapitalizeCityForDisplay(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"london", "London"},
		{"new york", "New York"},
		{"алматы", "Алматы"},
		{"", ""},
		{"saint-petersburg", "Saint-Petersburg"},
		{"al-madinah al-munawwarah", "Al-Madinah Al-Munawwarah"},
	}

	for _, tc := range cases {
		store := &mockUserStore{user: &models.User{City: tc.input}}
		r := newTestRouter(newHandler(store, &mockTaskManager{}, &mockGeocoder{}))

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/settings", nil))

		if tc.input == "" {
			continue
		}
		var resp models.UserSettingsResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, tc.want, resp.City, "input: %q", tc.input)
	}
}
