package transport

import (
	"fmt"
	"strings"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const maxConfirmationButtonsPerRow = 5

// richCallbackPrefix marks a confirmation that lives on a rich message, whose
// buttons are cleared differently from a plain text message's.
const richCallbackPrefix = "rich_"

func readPagesCallback(pages int) string {
	return fmt.Sprintf("read_pages_%d", pages)
}

func chunkInlineButtons(buttons []tgbotapi.InlineKeyboardButton, chunkSize int) [][]tgbotapi.InlineKeyboardButton {
	if len(buttons) == 0 {
		return nil
	}

	rows := make([][]tgbotapi.InlineKeyboardButton, 0, (len(buttons)+chunkSize-1)/chunkSize)
	for i := 0; i < len(buttons); i += chunkSize {
		end := i + chunkSize
		if end > len(buttons) {
			end = len(buttons)
		}
		rows = append(rows, buttons[i:end])
	}

	return rows
}

// prefixCallbacks returns a copy of rows with prefix prepended to every callback.
func prefixCallbacks(rows [][]tgbotapi.InlineKeyboardButton, prefix string) [][]tgbotapi.InlineKeyboardButton {
	out := make([][]tgbotapi.InlineKeyboardButton, len(rows))
	for i, row := range rows {
		out[i] = make([]tgbotapi.InlineKeyboardButton, len(row))
		for j, b := range row {
			if b.CallbackData != nil && !strings.HasPrefix(*b.CallbackData, prefix) {
				data := prefix + *b.CallbackData
				b.CallbackData = &data
			}
			out[i][j] = b
		}
	}
	return out
}

func (h *Handler) singlePageConfirmation(user *model.User) (string, [][]tgbotapi.InlineKeyboardButton) {
	messageText := h.localizationService.GetMessage(user.Language, localization.KeyReadSinglePageConfirmation)
	yesText := h.localizationService.GetMessage(user.Language, localization.KeyButtonYes)
	noText := h.localizationService.GetMessage(user.Language, localization.KeyButtonNo)

	buttons := []tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardButtonData(yesText, readPagesCallback(1)),
		tgbotapi.NewInlineKeyboardButtonData(noText, readPagesCallback(0)),
	}

	return messageText, [][]tgbotapi.InlineKeyboardButton{buttons}
}

// multiPageConfirmation lays out «Все N» as its own first row, the partial
// counts below it, and «Пока нет» last. The common answer is one tap at the top.
func (h *Handler) multiPageConfirmation(user *model.User) (string, [][]tgbotapi.InlineKeyboardButton) {
	messageText := h.localizationService.GetMessage(user.Language, localization.KeyHowManyPages)
	allText := h.localizationService.GetMessage(user.Language, localization.KeyButtonAll, user.PagesPerPrayer)
	noneText := h.localizationService.GetMessage(user.Language, localization.KeyButtonNoneRead)

	rows := make([][]tgbotapi.InlineKeyboardButton, 0, user.PagesPerPrayer/maxConfirmationButtonsPerRow+3)
	rows = append(rows, []tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardButtonData(allText, readPagesCallback(user.PagesPerPrayer)),
	})

	partial := make([]tgbotapi.InlineKeyboardButton, 0, user.PagesPerPrayer-1)
	for i := 1; i < user.PagesPerPrayer; i++ {
		partial = append(partial, tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("%d", i), readPagesCallback(i)))
	}
	rows = append(rows, chunkInlineButtons(partial, maxConfirmationButtonsPerRow)...)

	rows = append(rows, []tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardButtonData(noneText, readPagesCallback(0)),
	})

	return messageText, rows
}

// getConfirmationMessageAndButtons returns the confirmation text and buttons for a user.
func (h *Handler) getConfirmationMessageAndButtons(user *model.User) (string, [][]tgbotapi.InlineKeyboardButton) {
	if user.PagesPerPrayer == 1 {
		return h.singlePageConfirmation(user)
	}

	return h.multiPageConfirmation(user)
}
