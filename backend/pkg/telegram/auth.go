package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

	if !hmac.Equal([]byte(hash), []byte(expectedHashHex)) {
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

	var user TelegramUser
	if err := json.Unmarshal([]byte(userStr), &user); err != nil {
		return nil, fmt.Errorf("invalid user data: %w", err)
	}
	if user.ID == 0 {
		return nil, errors.New("user ID is missing")
	}

	return &WebAppData{
		User:     user,
		AuthDate: authDate,
		Hash:     hash,
		QueryID:  values.Get("query_id"),
	}, nil
}
