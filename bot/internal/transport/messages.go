package transport

import (
	"context"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// SendBroadcastMessage sends one broadcast message to a user (implements BroadcastSender for API).
func (h *Handler) SendBroadcastMessage(ctx context.Context, userID int64, text string) error {
	msg := tgbotapi.NewMessage(userID, text)
	return h.sendMessageSafe(ctx, userID, msg)
}

func (h *Handler) sendMessage(ctx context.Context, chatID int64, text string) error {
	msg := tgbotapi.NewMessage(chatID, text)
	return h.sendMessageSafe(ctx, chatID, msg)
}

func (h *Handler) sendMessageLocalized(ctx context.Context, chatID int64, key string, args ...interface{}) error {
	user, err := h.userService.GetUserByID(ctx, chatID)
	if err != nil {
		return err
	}
	msg := tgbotapi.NewMessage(chatID, h.localizationService.GetMessage(user.Language, key, args...))
	return h.sendSafe(ctx, user, msg)
}

//		unused code
//  func (h *Handler) sendWelcomeMessage(ctx context.Context, chatID int64) error {
//	user, err := h.userService.GetUserByID(ctx, chatID)
//	if err != nil {
//		return fmt.Errorf("sendWelcomeMessage: userService.GetUserByID: %w", err)
//	}
//
//	msg := tgbotapi.NewMessage(chatID, h.localizationService.GetMessage(user.Language, localization.KeyWelcomeMessage))
//	msg.ReplyMarkup = h.createMainKeyboard(user.Language)
//	return h.sendSafe(ctx, user, msg)
//}

// formatStreakMessage returns localized streak message
func (h *Handler) formatStreakMessage(language string, streak int) string {
	if streak == 1 {
		return h.localizationService.GetMessage(language, localization.KeyStreakDayOne)
	}
	dayWord := h.localizationService.PluralDay(language, streak)
	return h.localizationService.GetMessage(language, localization.KeyStreakDays, streak, dayWord)
}

// getStreakMilestoneMessage returns a celebration message if streak hits a milestone
func (h *Handler) getStreakMilestoneMessage(language string, streak int) string {
	milestones := map[int]bool{7: true, 14: true, 30: true, 60: true, 100: true}
	if !milestones[streak] {
		return ""
	}
	dayWord := h.localizationService.PluralDay(language, streak)
	return h.localizationService.GetMessage(language, localization.KeyStreakMilestone, streak, dayWord)
}

// createMainKeyboard is the one reply keyboard of the bot: Read and Stats on
// the first row, Settings (a Mini App button) on the second. Because Settings
// lives here, no message ever needs an inline URL button just to reach it.
func (h *Handler) createMainKeyboard(language string) replyKeyboard {
	get := h.localizationService.GetMessage
	rows := [][]replyButton{{
		{Text: get(language, localization.KeyButtonRead)},
		{Text: get(language, localization.KeyButtonStats)},
	}}
	if h.miniAppURL != "" {
		rows = append(rows, []replyButton{{
			Text:   get(language, localization.KeyButtonSettings),
			WebApp: &webAppInfo{URL: h.miniAppURL},
		}})
	}
	return replyKeyboard{Keyboard: rows, ResizeKeyboard: true}
}

func (h *Handler) sendMessageWithKeyboard(ctx context.Context, chatID int64, key string, args ...interface{}) error {
	user, err := h.userService.GetUserByID(ctx, chatID)
	if err != nil {
		return err
	}
	msg := tgbotapi.NewMessage(chatID, h.localizationService.GetMessage(user.Language, key, args...))
	msg.ReplyMarkup = h.createMainKeyboard(user.Language)
	return h.sendSafe(ctx, user, msg)
}
