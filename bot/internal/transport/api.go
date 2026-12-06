package transport

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/sirupsen/logrus"
)

type APIHandler struct {
	prayerHandler   PrayerHandler
	broadcastSender BroadcastSender
	log             *logrus.Logger
	db              HealthPinger
}

type HealthPinger interface {
	Ping(context.Context) error
}

type NotificationRequest struct {
	UserID     int64  `json:"user_id"`
	PrayerName string `json:"prayer_name,omitempty"`
}

type BroadcastSendRequest struct {
	UserID int64  `json:"user_id"`
	Text   string `json:"text"`
}

type PrayerHandler interface {
	HandlePrayerTimeWithName(ctx context.Context, userID int64, prayerName string) error
}

// BroadcastSender sends one broadcast message to a user (used by backend consumer).
type BroadcastSender interface {
	SendBroadcastMessage(ctx context.Context, userID int64, text string) error
}

func NewAPIHandler(prayerHandler PrayerHandler, broadcastSender BroadcastSender, log *logrus.Logger, db HealthPinger) *APIHandler {
	return &APIHandler{
		prayerHandler:   prayerHandler,
		broadcastSender: broadcastSender,
		log:             log,
		db:              db,
	}
}

func (h *APIHandler) StartAPIServer(port string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/notify", h.handleNotification)
	mux.HandleFunc("/api/broadcast-send", h.handleBroadcastSend)
	mux.HandleFunc("/health", h.handleHealth)
	mux.HandleFunc("/live", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,   // максимум времени на чтение запроса
		WriteTimeout: 10 * time.Second,  // максимум времени на ответ
		IdleTimeout:  120 * time.Second, // время простоя keep-alive соединений
	}

	h.log.Infof("Starting API server on port %s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("HTTP server error: %v", err)
	}
}

func (h *APIHandler) handleNotification(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req NotificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.log.Errorf("Failed to decode notification request: %v", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	if err := h.prayerHandler.HandlePrayerTimeWithName(ctx, req.UserID, req.PrayerName); err != nil {
		h.log.Errorf("Failed to handle prayer time for user %d: %v", req.UserID, err)
		http.Error(w, "Failed to process notification", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

func (h *APIHandler) handleBroadcastSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req BroadcastSendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.log.Errorf("Failed to decode broadcast-send request: %v", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	if err := h.broadcastSender.SendBroadcastMessage(ctx, req.UserID, req.Text); err != nil {
		h.log.Errorf("Failed to send broadcast to user %d: %v", req.UserID, err)
		http.Error(w, "Failed to send message", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

func (h *APIHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable", "database": "unavailable"})
		return
	}
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "database": "ok"})
}
