package prayercache

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bradfitz/latlong"
	"github.com/sirupsen/logrus"

	redisclient "github.com/azdaev/quran-habit-bot/backend/internal/redis"
)

// Location holds a lat/lng pair for warmup.
type Location struct {
	Lat float64
	Lng float64
}

// PrayerCache manages prayer times with Redis caching.
type PrayerCache struct {
	redis      *redisclient.Client
	httpClient *http.Client
	log        *logrus.Logger
}

// NewPrayerCache creates a new PrayerCache.
func NewPrayerCache(redis *redisclient.Client, log *logrus.Logger) *PrayerCache {
	return &PrayerCache{
		redis:      redis,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		log:        log,
	}
}

// redisMonthKey returns the Redis key for a month's prayer times.
func redisMonthKey(lat, lng float64, year int, month time.Month) string {
	return fmt.Sprintf("prayer_times:%.4f:%.4f:%d:%d", lat, lng, year, int(month))
}

// aladhanMonthResponse is the top-level response from Aladhan monthly API.
type aladhanMonthResponse struct {
	Data []aladhanDayData `json:"data"`
}

type aladhanDayData struct {
	Timings map[string]string `json:"timings"`
	Date    struct {
		Gregorian struct {
			Date  string `json:"date"` // "DD-MM-YYYY"
			Year  string `json:"year"`
			Month struct {
				Number int `json:"number"`
			} `json:"month"`
			Day string `json:"day"`
		} `json:"gregorian"`
	} `json:"date"`
}

// fetchMonthFromAPI fetches a full month of prayer times from Aladhan and returns
// a map of date(YYYY-MM-DD) -> prayerName -> UTC time.
func (c *PrayerCache) fetchMonthFromAPI(ctx context.Context, lat, lng float64, year int, month time.Month) (map[string]map[string]time.Time, error) {
	tz := latlong.LookupZoneName(lat, lng)
	if tz == "" {
		return nil, fmt.Errorf("timezone not found for %.4f,%.4f", lat, lng)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("load timezone %s: %w", tz, err)
	}

	url := fmt.Sprintf("https://api.aladhan.com/v1/calendar/%d/%d?latitude=%f&longitude=%f&method=2",
		year, int(month), lat, lng)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("aladhan monthly API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aladhan monthly API returned status %d", resp.StatusCode)
	}

	var apiResp aladhanMonthResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode aladhan response: %w", err)
	}

	prayerNames := []string{"Fajr", "Dhuhr", "Asr", "Maghrib", "Isha"}
	result := make(map[string]map[string]time.Time, len(apiResp.Data))

	for _, day := range apiResp.Data {
		// Parse date from "DD-MM-YYYY" -> "YYYY-MM-DD"
		parts := strings.Split(day.Date.Gregorian.Date, "-")
		if len(parts) != 3 {
			continue
		}
		dateStr := fmt.Sprintf("%s-%s-%s", parts[2], parts[1], parts[0])

		dayPrayers := make(map[string]time.Time, len(prayerNames))
		for _, name := range prayerNames {
			rawTime, ok := day.Timings[name]
			if !ok {
				continue
			}
			// Strip timezone suffix — take first 5 chars "HH:MM"
			if len(rawTime) < 5 {
				continue
			}
			hhmm := rawTime[:5]

			localTime, parseErr := time.ParseInLocation("2006-01-02 15:04",
				fmt.Sprintf("%s %s", dateStr, hhmm), loc)
			if parseErr != nil {
				c.log.Warnf("prayer_cache: parse %s %s: %v", name, dateStr, parseErr)
				continue
			}
			dayPrayers[strings.ToLower(name)] = localTime.UTC()
		}
		result[dateStr] = dayPrayers
	}

	return result, nil
}

const redisTTL = 62 * 24 * time.Hour // ~2 months

// EnsureMonth populates Redis with a month's prayer times if not already cached.
// Used by WarmUp and PrefetchNextMonthIfNeeded where we don't need the data back.
func (c *PrayerCache) EnsureMonth(ctx context.Context, lat, lng float64, year int, month time.Month) error {
	_, err := c.getMonth(ctx, lat, lng, year, month)
	return err
}

// getMonth returns a month's prayer times, checking Redis first, then fetching from the API.
// Single Redis round-trip in the common case.
func (c *PrayerCache) getMonth(ctx context.Context, lat, lng float64, year int, month time.Month) (map[string]map[string]time.Time, error) {
	rKey := redisMonthKey(lat, lng, year, month)

	// Try Redis first
	val, err := c.redis.Get(ctx, rKey)
	if err == nil && val != "" {
		return deserializeMonth(val)
	}

	// Fetch from Aladhan API
	monthData, err := c.fetchMonthFromAPI(ctx, lat, lng, year, month)
	if err != nil {
		return nil, fmt.Errorf("fetch month %d/%d for %.4f,%.4f: %w", year, int(month), lat, lng, err)
	}

	// Serialize and store in Redis
	serialized := make(map[string]map[string]int64, len(monthData))
	for date, prayers := range monthData {
		pmap := make(map[string]int64, len(prayers))
		for name, t := range prayers {
			pmap[name] = t.Unix()
		}
		serialized[date] = pmap
	}

	data, jsonErr := json.Marshal(serialized)
	if jsonErr != nil {
		c.log.Warnf("prayercache: failed to marshal month data for Redis (%s): %v", rKey, jsonErr)
	} else if err := c.redis.Set(ctx, rKey, string(data), redisTTL); err != nil {
		c.log.Warnf("prayercache: failed to write month data to Redis (%s): %v", rKey, err)
	}

	return monthData, nil
}

// deserializeMonth converts the Redis JSON representation to a map of date -> prayer -> UTC time.
func deserializeMonth(val string) (map[string]map[string]time.Time, error) {
	var stored map[string]map[string]int64
	if err := json.Unmarshal([]byte(val), &stored); err != nil {
		return nil, fmt.Errorf("unmarshal Redis data: %w", err)
	}

	result := make(map[string]map[string]time.Time, len(stored))
	for date, prayers := range stored {
		dayMap := make(map[string]time.Time, len(prayers))
		for name, ts := range prayers {
			dayMap[name] = time.Unix(ts, 0).UTC()
		}
		result[date] = dayMap
	}
	return result, nil
}

// GetPrayerTime returns the UTC time for a specific prayer on a specific date.
func (c *PrayerCache) GetPrayerTime(ctx context.Context, lat, lng float64, date string, prayerName string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: %w", date, err)
	}
	monthData, err := c.getMonth(ctx, lat, lng, t.Year(), t.Month())
	if err != nil {
		c.log.Warnf("prayer_cache: getMonth failed for %.4f,%.4f, using fallback time: %v", lat, lng, err)
		return c.fallbackPrayerTime(lat, lng, date, prayerName)
	}

	name := strings.ToLower(prayerName)
	dayData, ok := monthData[date]
	if !ok {
		return time.Time{}, fmt.Errorf("no data for date %s at %.4f,%.4f", date, lat, lng)
	}
	pTime, ok := dayData[name]
	if !ok {
		return time.Time{}, fmt.Errorf("prayer %q not found for %s at %.4f,%.4f", name, date, lat, lng)
	}
	return pTime, nil
}

// fallbackPrayerTime returns an approximate UTC time for a single prayer when the API is unavailable.
func (c *PrayerCache) fallbackPrayerTime(lat, lng float64, date string, prayerName string) (time.Time, error) {
	fallbacks, err := c.fallbackDayPrayers(lat, lng, date, false)
	if err != nil {
		return time.Time{}, err
	}
	name := strings.ToLower(prayerName)
	pTime, ok := fallbacks[name]
	if !ok {
		return time.Time{}, fmt.Errorf("prayer %q not found in fallback times", name)
	}
	return pTime, nil
}

// GetDayPrayers returns all prayer times for a user on a given date.
// If filterFuture is true, only returns prayers where time > time.Now().UTC().
// Falls back to approximate static times if the API and cache are unavailable.
func (c *PrayerCache) GetDayPrayers(ctx context.Context, lat, lng float64, date string, filterFuture bool) (map[string]time.Time, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q: %w", date, err)
	}
	monthData, err := c.getMonth(ctx, lat, lng, t.Year(), t.Month())
	if err != nil {
		c.log.Warnf("prayer_cache: getMonth failed for %.4f,%.4f, using fallback times: %v", lat, lng, err)
		return c.fallbackDayPrayers(lat, lng, date, filterFuture)
	}

	dayData, ok := monthData[date]
	if !ok {
		return nil, fmt.Errorf("no data for date %s at %.4f,%.4f", date, lat, lng)
	}

	now := time.Now().UTC()
	result := make(map[string]time.Time, len(dayData))
	for name, pt := range dayData {
		if filterFuture && !pt.After(now) {
			continue
		}
		result[name] = pt
	}
	return result, nil
}

// fallbackDayPrayers returns approximate prayer times when the API is unavailable.
// Uses static local times: Fajr 04:00, Dhuhr 12:00, Asr 15:00, Maghrib 18:00, Isha 20:00.
func (c *PrayerCache) fallbackDayPrayers(lat, lng float64, date string, filterFuture bool) (map[string]time.Time, error) {
	tz := latlong.LookupZoneName(lat, lng)
	if tz == "" {
		return nil, fmt.Errorf("timezone not found for %.4f,%.4f — cannot compute fallback", lat, lng)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("load timezone %s: %w", tz, err)
	}

	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q: %w", date, err)
	}

	fallbacks := map[string]int{
		"fajr": 4, "dhuhr": 12, "asr": 15, "maghrib": 18, "isha": 20,
	}

	now := time.Now().UTC()
	result := make(map[string]time.Time, len(fallbacks))
	for name, hour := range fallbacks {
		localTime := time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, loc)
		utcTime := localTime.UTC()
		if filterFuture && !utcTime.After(now) {
			continue
		}
		result[name] = utcTime
	}
	return result, nil
}

// CurrentPrayerAt returns the most-recently-passed prayer name at the given coordinates
// for the given UTC time. Pre-dawn (now is before today's Fajr) returns "isha" so that
// callers treating prayer name as a day-phase signal get the same value as late evening.
func (c *PrayerCache) CurrentPrayerAt(ctx context.Context, lat, lng float64, now time.Time) (string, error) {
	today := now.UTC().Format("2006-01-02")
	prayers, err := c.GetDayPrayers(ctx, lat, lng, today, false)
	if err != nil {
		return "", fmt.Errorf("get day prayers for %s: %w", today, err)
	}
	return pickCurrentPrayer(prayers, now), nil
}

// pickCurrentPrayer returns the prayer most-recently-passed at `now` from a map of
// prayer→time. If none have passed, returns "isha" (pre-dawn carry-over from yesterday).
func pickCurrentPrayer(prayers map[string]time.Time, now time.Time) string {
	var name string
	var latest time.Time
	for n, t := range prayers {
		if t.After(now) {
			continue
		}
		if name == "" || t.After(latest) {
			name = n
			latest = t
		}
	}
	if name == "" {
		return "isha"
	}
	return name
}

// PrefetchNextMonthIfNeeded checks if today is day >= 25 and prefetches next month.
func (c *PrayerCache) PrefetchNextMonthIfNeeded(ctx context.Context, lat, lng float64) {
	today := time.Now().UTC()
	if today.Day() < 25 {
		return
	}
	next := today.AddDate(0, 1, 0)
	if err := c.EnsureMonth(ctx, lat, lng, next.Year(), next.Month()); err != nil {
		c.log.Warnf("prayer_cache: prefetch next month for %.4f,%.4f: %v", lat, lng, err)
	}
}

// WarmUp loads prayer times for all provided locations into Redis.
// Runs concurrently with max 10 goroutines.
func (c *PrayerCache) WarmUp(ctx context.Context, locations []Location) {
	if len(locations) == 0 {
		return
	}

	now := time.Now().UTC()
	thisYear, thisMonth := now.Year(), now.Month()

	months := [][2]int{{thisYear, int(thisMonth)}}
	if now.Day() >= 25 {
		next := now.AddDate(0, 1, 0)
		months = append(months, [2]int{next.Year(), int(next.Month())})
	}

	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup

	for _, loc := range locations {
		for _, ym := range months {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if err := c.EnsureMonth(ctx, loc.Lat, loc.Lng, ym[0], time.Month(ym[1])); err != nil {
					c.log.Warnf("prayer_cache: warmup %.4f,%.4f %d/%d: %v", loc.Lat, loc.Lng, ym[0], ym[1], err)
				}
			}()
		}
	}

	wg.Wait()
	c.log.Infof("prayer_cache: warmup complete for %d locations", len(locations))
}
