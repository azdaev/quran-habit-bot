package backend

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetCurrentPrayer_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/prayer/current" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("city"); got != "Saint Petersburg" {
			t.Errorf("city query = %q, want %q", got, "Saint Petersburg")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"prayer":"isha"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	got, err := c.GetCurrentPrayer(context.Background(), "Saint Petersburg")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "isha" {
		t.Errorf("got %q, want %q", got, "isha")
	}
}

func TestGetCurrentPrayer_NonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "city not found", http.StatusNotFound)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	if _, err := c.GetCurrentPrayer(context.Background(), "nowhere"); err == nil {
		t.Fatal("expected error on non-200, got nil")
	}
}

func TestGetCurrentPrayer_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"prayer":"fajr"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.GetCurrentPrayer(ctx, "london"); err == nil {
		t.Fatal("expected context-cancelled error, got nil")
	}
}
