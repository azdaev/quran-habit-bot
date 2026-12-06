package geocoding

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// ErrCityNotFound means geocoding succeeded but the city does not exist.
// Any other error from GetCoordinates means the lookup itself failed
// (backend down, timeout, bad response) — the city may well be valid.
var ErrCityNotFound = errors.New("city not found")

type Client struct {
	backendURL string
	httpClient *http.Client
}

type Location struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

func NewClient(backendURL string) *Client {
	return &Client{
		backendURL: backendURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) GetCoordinates(city string) (*Location, error) {
	reqURL := fmt.Sprintf("%s/internal/v1/geocoding?city=%s", c.backendURL, url.QueryEscape(city))
	resp, err := c.httpClient.Get(reqURL) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("geocoding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrCityNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("geocoding API returned status %d", resp.StatusCode)
	}

	var coords struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&coords); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &Location{
		Latitude:  coords.Lat,
		Longitude: coords.Lng,
	}, nil
}
