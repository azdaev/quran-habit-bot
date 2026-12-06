package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bradfitz/latlong"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// City is a row in the cities table — the canonical (city, coords, timezone) mapping.
type City struct {
	NameNormalized string
	Lat            float64
	Lng            float64
	Tz             string
}

// CitiesService is the single source of truth for city→coordinates lookup.
// The table is populated lazily by GeocodingService on geocoding misses.
type CitiesService struct {
	db *pgxpool.Pool
}

func NewCitiesService(db *pgxpool.Pool) *CitiesService {
	return &CitiesService{db: db}
}

// normalize mirrors the key format used in the cities.name_normalized column.
func normalizeCityName(city string) string {
	return strings.ToLower(strings.TrimSpace(city))
}

// Get returns the city row for the given name. The input is normalized
// internally, so callers may pass either raw or pre-normalized strings.
// Returns (nil, nil) when the row does not exist — this is a miss, not an error.
func (s *CitiesService) Get(ctx context.Context, city string) (*City, error) {
	name := normalizeCityName(city)
	if name == "" {
		return nil, nil
	}

	var row City
	err := s.db.QueryRow(ctx,
		`SELECT name_normalized, lat, lng, COALESCE(tz, '') FROM cities WHERE name_normalized = $1`,
		name,
	).Scan(&row.NameNormalized, &row.Lat, &row.Lng, &row.Tz)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("cities: get %q: %w", name, err)
	}
	return &row, nil
}

// Upsert inserts a new city row, or leaves the existing row untouched. We
// prefer DO NOTHING over DO UPDATE: once geocoded, a city keeps its
// coordinates stable, matching the lifetime behavior of the old Redis cache.
// To correct a bad geocode, operators delete the row and let the next lookup
// re-populate it.
func (s *CitiesService) Upsert(ctx context.Context, city string, lat, lng float64) error {
	name := normalizeCityName(city)
	if name == "" {
		return fmt.Errorf("cities: upsert with empty name")
	}
	// tz is the IANA zone for this location; "" (unknown) is stored as NULL so the
	// streak/daily queries fall back to UTC rather than failing on an empty zone.
	var tz *string
	if z := latlong.LookupZoneName(lat, lng); z != "" {
		tz = &z
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO cities (name_normalized, lat, lng, tz)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (name_normalized) DO NOTHING`,
		name, lat, lng, tz,
	)
	if err != nil {
		return fmt.Errorf("cities: upsert %q: %w", name, err)
	}
	return nil
}

// BackfillTimezones resolves and stores the IANA timezone for every city row that
// is missing one. It is idempotent and cheap (one UPDATE per city, a few hundred
// rows total), and is meant to run once at backend startup after migrations.
func (s *CitiesService) BackfillTimezones(ctx context.Context) (int, error) {
	rows, err := s.db.Query(ctx,
		`SELECT name_normalized, lat, lng, COALESCE(tz, '') FROM cities WHERE tz IS NULL`)
	if err != nil {
		return 0, fmt.Errorf("cities: backfill tz query: %w", err)
	}
	defer rows.Close()

	type pending struct {
		name string
		tz   string
	}
	var todo []pending
	for rows.Next() {
		var c City
		if err := rows.Scan(&c.NameNormalized, &c.Lat, &c.Lng, &c.Tz); err != nil {
			return 0, fmt.Errorf("cities: backfill tz scan: %w", err)
		}
		if c.Tz == "" {
			if z := latlong.LookupZoneName(c.Lat, c.Lng); z != "" {
				todo = append(todo, pending{name: c.NameNormalized, tz: z})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("cities: backfill tz iterate: %w", err)
	}

	updated := 0
	for _, p := range todo {
		if _, err := s.db.Exec(ctx,
			`UPDATE cities SET tz = $1 WHERE name_normalized = $2`,
			p.tz, p.name,
		); err != nil {
			return updated, fmt.Errorf("cities: backfill tz update %q: %w", p.name, err)
		}
		updated++
	}
	return updated, nil
}

// ListAll returns every row — used by the prayer cache warmup at startup.
func (s *CitiesService) ListAll(ctx context.Context) ([]City, error) {
	rows, err := s.db.Query(ctx,
		`SELECT name_normalized, lat, lng, COALESCE(tz, '') FROM cities`)
	if err != nil {
		return nil, fmt.Errorf("cities: list all: %w", err)
	}
	defer rows.Close()

	var result []City
	for rows.Next() {
		var c City
		if err := rows.Scan(&c.NameNormalized, &c.Lat, &c.Lng, &c.Tz); err != nil {
			return nil, fmt.Errorf("cities: scan: %w", err)
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cities: iterate: %w", err)
	}
	return result, nil
}
