package transport

import (
	"errors"
	"testing"
)

func TestIsBotBlocked(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "bot blocked by user",
			err:      errors.New("Forbidden: bot was blocked by the user"),
			expected: true,
		},
		{
			name:     "user deactivated",
			err:      errors.New("Forbidden: user is deactivated"),
			expected: true,
		},
		{
			name:     "chat not found",
			err:      errors.New("Bad Request: chat not found"),
			expected: true,
		},
		{
			name:     "the user has blocked the bot",
			err:      errors.New("Forbidden: the user has blocked the bot"),
			expected: true,
		},
		{
			name:     "bot can't initiate conversation",
			err:      errors.New("Forbidden: bot can't initiate conversation with a user"),
			expected: true,
		},
		{
			name:     "user is deleted",
			err:      errors.New("Bad Request: user is deleted"),
			expected: true,
		},
		{
			name:     "case insensitive - bot blocked",
			err:      errors.New("FORBIDDEN: BOT WAS BLOCKED BY THE USER"),
			expected: true,
		},
		{
			name:     "generic error",
			err:      errors.New("Internal Server Error"),
			expected: false,
		},
		{
			name:     "timeout error",
			err:      errors.New("Request timeout"),
			expected: false,
		},
		{
			name:     "regex match - forbidden blocked",
			err:      errors.New("Forbidden: user blocked the bot permanently"),
			expected: true,
		},
		{
			name:     "regex match - forbidden deactivated",
			err:      errors.New("Forbidden: account was deactivated by user"),
			expected: true,
		},
		{
			name:     "regex match - bad request chat not found",
			err:      errors.New("Bad Request: specified chat not found"),
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isBotBlocked(tt.err)
			if result != tt.expected {
				t.Errorf("isBotBlocked() = %v, expected %v for error: %v", result, tt.expected, tt.err)
			}
		})
	}
}
