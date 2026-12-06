package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TelegramUser represents user data from Telegram Web App
type TelegramUser struct {
	ID           int64  `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name,omitempty"`
	Username     string `json:"username,omitempty"`
	LanguageCode string `json:"language_code,omitempty"`
}

// WebAppData represents the validated Telegram Web App init data
type WebAppData struct {
	User       TelegramUser `json:"user"`
	AuthDate   int64        `json:"auth_date"`
	Hash       string       `json:"hash"`
	QueryID    string       `json:"query_id,omitempty"`
	StartParam string       `json:"start_param,omitempty"`
}

// ValidateInitData validates Telegram Web App init data
func ValidateInitData(initData, botToken string) (*WebAppData, error) {
	// Parse URL encoded init data
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse init data: %w", err)
	}

	// Extract hash
	hash := values.Get("hash")
	if hash == "" {
		return nil, errors.New("hash is missing")
	}

	// Remove hash from values for verification
	values.Del("hash")

	// Create data check string
	var pairs []string
	for key, vals := range values {
		if len(vals) > 0 {
			pairs = append(pairs, fmt.Sprintf("%s=%s", key, vals[0]))
		}
	}
	sort.Strings(pairs)
	dataCheckString := strings.Join(pairs, "\n")

	// Create secret key using bot token
	secretKey := hmac.New(sha256.New, []byte("WebAppData"))
	secretKey.Write([]byte(botToken))

	// Calculate expected hash
	expectedHash := hmac.New(sha256.New, secretKey.Sum(nil))
	expectedHash.Write([]byte(dataCheckString))
	expectedHashHex := hex.EncodeToString(expectedHash.Sum(nil))

	// Compare hashes
	if hash != expectedHashHex {
		return nil, errors.New("invalid hash")
	}

	// Check auth date (should be within last 24 hours)
	authDateStr := values.Get("auth_date")
	if authDateStr == "" {
		return nil, errors.New("auth_date is missing")
	}

	authDate, err := strconv.ParseInt(authDateStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid auth_date: %w", err)
	}

	if time.Now().Unix()-authDate > 86400 { // 24 hours
		return nil, errors.New("auth data is too old")
	}

	// Parse user data
	userStr := values.Get("user")
	if userStr == "" {
		return nil, errors.New("user data is missing")
	}

	// Simple user parsing (in production, use JSON unmarshaling)
	userID, err := extractUserID(userStr)
	if err != nil {
		return nil, fmt.Errorf("failed to extract user ID: %w", err)
	}

	return &WebAppData{
		User: TelegramUser{
			ID: userID,
		},
		AuthDate: authDate,
		Hash:     hash,
		QueryID:  values.Get("query_id"),
	}, nil
}

// extractUserID extracts user ID from JSON-like user string
func extractUserID(userStr string) (int64, error) {
	// Simple extraction - find "id":number pattern
	start := strings.Index(userStr, `"id":`)
	if start == -1 {
		return 0, errors.New("user ID not found")
	}

	start += 5 // Skip `"id":`
	end := start
	for end < len(userStr) && (userStr[end] >= '0' && userStr[end] <= '9') {
		end++
	}

	if end == start {
		return 0, errors.New("invalid user ID format")
	}

	return strconv.ParseInt(userStr[start:end], 10, 64)
}
