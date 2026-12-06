package consumer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// BotNotifier delivers messages to the Telegram bot HTTP API.
type BotNotifier interface {
	SendPrayerNotification(userID int64, prayerName string) error
	SendBroadcast(userID int64, text string) error
}

type httpBotNotifier struct {
	botURL     string
	httpClient *http.Client
}

func newHTTPBotNotifier(botURL string, httpClient *http.Client) BotNotifier {
	return &httpBotNotifier{botURL: botURL, httpClient: httpClient}
}

func (n *httpBotNotifier) SendPrayerNotification(userID int64, prayerName string) error {
	body, err := json.Marshal(NotificationRequest{UserID: userID, PrayerName: prayerName})
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	resp, err := n.httpClient.Post(n.botURL+"/api/notify", "application/json", bytes.NewBuffer(body))
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bot returned status %d", resp.StatusCode)
	}
	return nil
}

func (n *httpBotNotifier) SendBroadcast(userID int64, text string) error {
	body, err := json.Marshal(BroadcastSendRequest{UserID: userID, Text: text})
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	resp, err := n.httpClient.Post(n.botURL+"/api/broadcast-send", "application/json", bytes.NewBuffer(body))
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bot returned status %d", resp.StatusCode)
	}
	return nil
}
