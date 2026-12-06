package services

import "context"

// Geocoder resolves a city name to coordinates.
// *GeocodingService implements this; use it in tests to inject a stub.
type Geocoder interface {
	GetCoordinates(ctx context.Context, city string) (*Coordinates, error)
}
