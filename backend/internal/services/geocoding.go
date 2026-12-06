package services

import (
	"context"
	"fmt"
	"math"

	"github.com/azdaev/quran-habit-bot/backend/internal/clients"

	"github.com/sirupsen/logrus"
)

// GeocodingService resolves city name → coordinates.
//
// Lookup path: cities table → OpenWeather. On a table miss, the OpenWeather
// result is upserted back into the cities table so subsequent lookups are
// served locally. This is the single entry point for any coordinate lookup
// in the backend — producer, consumer, and handlers all go through it.
type GeocodingService struct {
	cities    *CitiesService
	geocoding *clients.GeocodingClient
	log       *logrus.Logger
}

type Coordinates struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

func NewGeocodingService(cities *CitiesService, geocoding *clients.GeocodingClient, log *logrus.Logger) *GeocodingService {
	return &GeocodingService{
		cities:    cities,
		geocoding: geocoding,
		log:       log,
	}
}

// ErrCityNotFound is returned when the geocoding API cannot find a city.
var ErrCityNotFound = fmt.Errorf("city not found")

// GetCoordinates returns the coordinates for a city. The input is normalized
// (lowercased, trimmed) before lookup so callers do not need to pre-normalize.
func (s *GeocodingService) GetCoordinates(ctx context.Context, city string) (*Coordinates, error) {
	normalized := normalizeCityName(city)
	if normalized == "" {
		return nil, fmt.Errorf("city cannot be empty")
	}

	// 1. cities table — the hot path.
	row, err := s.cities.Get(ctx, normalized)
	if err != nil {
		return nil, err
	}
	if row != nil {
		return &Coordinates{Lat: row.Lat, Lng: row.Lng}, nil
	}

	// 2. Miss — fetch from OpenWeather.
	raw, err := s.geocoding.GetCoordinates(ctx, city)
	if err != nil {
		return nil, err
	}
	coords := &Coordinates{
		Lat: math.Round(raw.Latitude*10000) / 10000,
		Lng: math.Round(raw.Longitude*10000) / 10000,
	}

	// 3. Populate cities for next time. Upsert failure is non-fatal — we still
	// have valid coords for the caller.
	if err := s.cities.Upsert(ctx, normalized, coords.Lat, coords.Lng); err != nil {
		s.log.Warnf("cities: upsert %q failed (non-fatal): %v", normalized, err)
	} else {
		s.log.Infof("cities: upserted %q (%.4f, %.4f)", normalized, coords.Lat, coords.Lng)
	}

	return coords, nil
}
