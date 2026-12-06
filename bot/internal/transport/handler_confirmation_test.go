package transport

import (
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newConfirmationTestHandler() *Handler {
	return &Handler{
		localizationService: localization.NewService(),
	}
}

func TestReadPagesCallback(t *testing.T) {
	assert.Equal(t, "read_pages_3", readPagesCallback(3))
}

func TestChunkInlineButtons(t *testing.T) {
	buttons := []tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardButtonData("1", "a"),
		tgbotapi.NewInlineKeyboardButtonData("2", "b"),
		tgbotapi.NewInlineKeyboardButtonData("3", "c"),
		tgbotapi.NewInlineKeyboardButtonData("4", "d"),
		tgbotapi.NewInlineKeyboardButtonData("5", "e"),
		tgbotapi.NewInlineKeyboardButtonData("6", "f"),
	}

	rows := chunkInlineButtons(buttons, 5)
	require.Len(t, rows, 2)
	assert.Len(t, rows[0], 5)
	assert.Len(t, rows[1], 1)
}

func TestGetConfirmationMessageAndButtons_SinglePage(t *testing.T) {
	handler := newConfirmationTestHandler()
	user := &model.User{Language: "en", PagesPerPrayer: 1}

	text, rows := handler.getConfirmationMessageAndButtons(user)

	assert.Equal(t, "Did you read the page?", text)
	require.Len(t, rows, 1)
	require.Len(t, rows[0], 2)
	require.NotNil(t, rows[0][0].CallbackData)
	require.NotNil(t, rows[0][1].CallbackData)
	assert.Equal(t, "read_pages_1", *rows[0][0].CallbackData)
	assert.Equal(t, "read_pages_0", *rows[0][1].CallbackData)
}

func TestGetConfirmationMessageAndButtons_MultiPage(t *testing.T) {
	handler := newConfirmationTestHandler()
	user := &model.User{Language: "en", PagesPerPrayer: 6}

	text, rows := handler.getConfirmationMessageAndButtons(user)

	assert.Equal(t, "How many pages did you read?", text)
	// «All 6» alone on top, 1..5 in the middle, «Not yet» alone at the bottom.
	require.Len(t, rows, 3)
	require.Len(t, rows[0], 1)
	require.Len(t, rows[1], 5)
	require.Len(t, rows[2], 1)
	assert.Equal(t, "All 6", rows[0][0].Text)
	assert.Equal(t, "read_pages_6", *rows[0][0].CallbackData)
	assert.Equal(t, "read_pages_1", *rows[1][0].CallbackData)
	assert.Equal(t, "read_pages_5", *rows[1][4].CallbackData)
	assert.Equal(t, "Not yet", rows[2][0].Text)
	assert.Equal(t, "read_pages_0", *rows[2][0].CallbackData)
}

func TestGetConfirmationMessageAndButtons_MultiPage_SevenPagesWrapsPartials(t *testing.T) {
	handler := newConfirmationTestHandler()
	user := &model.User{Language: "ru", PagesPerPrayer: 7}

	_, rows := handler.getConfirmationMessageAndButtons(user)

	require.Len(t, rows, 4)
	assert.Equal(t, "Все 7", rows[0][0].Text)
	assert.Len(t, rows[1], 5)
	assert.Len(t, rows[2], 1)
	assert.Equal(t, "Пока нет", rows[3][0].Text)
}

func TestPrefixCallbacks(t *testing.T) {
	rows := [][]tgbotapi.InlineKeyboardButton{{tgbotapi.NewInlineKeyboardButtonData("x", "read_pages_2")}}

	out := prefixCallbacks(rows, richCallbackPrefix)

	assert.Equal(t, "rich_read_pages_2", *out[0][0].CallbackData)
	assert.Equal(t, "read_pages_2", *rows[0][0].CallbackData, "input must not be mutated")
	assert.Equal(t, "rich_read_pages_2", *prefixCallbacks(out, richCallbackPrefix)[0][0].CallbackData, "idempotent")
}
