package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type GeocodingClient struct {
	apiKey string
	client *http.Client
}

type Coordinates struct {
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

func NewGeocodingClient(apiKey string) *GeocodingClient {
	return &GeocodingClient{
		apiKey: apiKey,
		client: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				DisableKeepAlives: true,
			},
		},
	}
}

func (c *GeocodingClient) GetCoordinates(ctx context.Context, city string) (*Coordinates, error) {
	baseURL := "https://api.openweathermap.org/geo/1.0/direct"
	params := url.Values{}
	params.Add("q", city)
	params.Add("limit", "1")
	params.Add("appid", c.apiKey)

	reqURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API request failed with status: %d", resp.StatusCode)
	}

	var locations []Coordinates
	if err := json.NewDecoder(resp.Body).Decode(&locations); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(locations) == 0 {
		return nil, fmt.Errorf("city not found: %s", city)
	}

	return &locations[0], nil
}
