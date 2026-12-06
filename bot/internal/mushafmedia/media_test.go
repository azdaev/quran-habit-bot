package mushafmedia

import (
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestValidFileID(t *testing.T) {
	// The two rejects that actually reached prod: `test_dark_id` sat on page
	// 181's dark column, and SaveFileID's dark branch inserts '' for file_id.
	cases := map[string]bool{
		"BQACAgIAAxkDAAIB1mZ8QhqLxYzT0nR9pKcVfWgHsLmNAAJxAANBLUlLZ0hVQXlyZmk0BA": true,
		"BQACAgIAAxkDAAIB1mZ8QhqLxYzT0nR9pKcVfWgHsLmN":                           true,
		"test_dark_id":                        false,
		"":                                    false,
		"short":                               false,
		"has spaces in it and is long enough": false,
		"has/slashes/which/telegram/never/emits/xxxxx": false,
	}

	for in, want := range cases {
		if got := ValidFileID(in); got != want {
			t.Errorf("ValidFileID(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSentFileID(t *testing.T) {
	photo := tgbotapi.Message{Photo: []tgbotapi.PhotoSize{{FileID: "small"}, {FileID: "large"}}}
	if got := SentFileID(photo); got != "large" {
		t.Errorf("SentFileID(photo) = %q, want the largest size", got)
	}
	doc := tgbotapi.Message{Document: &tgbotapi.Document{FileID: "doc"}}
	if got := SentFileID(doc); got != "doc" {
		t.Errorf("SentFileID(document) = %q, want doc", got)
	}
	if got := SentFileID(tgbotapi.Message{}); got != "" {
		t.Errorf("SentFileID(empty) = %q, want empty", got)
	}
}
