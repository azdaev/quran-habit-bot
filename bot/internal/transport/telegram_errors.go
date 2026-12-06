package transport

import (
	"context"
	"regexp"
	"strings"

	"github.com/azdaev/quran-habit-bot/internal/model"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var blockedRegexes = []*regexp.Regexp{
	regexp.MustCompile(`forbidden.*blocked`),
	regexp.MustCompile(`forbidden.*deactivated`),
	regexp.MustCompile(`bad request.*chat not found`),
}

func isBotBlocked(err error) bool {
	if err == nil {
		return false
	}

	errMsg := strings.ToLower(err.Error())

	blockedPatterns := []string{
		"forbidden: bot was blocked by the user",
		"forbidden: user is deactivated",
		"bad request: chat not found",
		"forbidden: the user has blocked the bot",
		"bot can't initiate conversation with a user",
		"user is deleted",
		"blocked",
		"user_is_blocked",
	}

	for _, pattern := range blockedPatterns {
		if strings.Contains(errMsg, pattern) {
			return true
		}
	}

	for _, regex := range blockedRegexes {
		if regex.MatchString(errMsg) {
			return true
		}
	}

	return false
}

func (h *Handler) handleTelegramError(ctx context.Context, userID int64, err error) error {
	if err == nil {
		return nil
	}

	if isBotBlocked(err) {
		h.log.Warnf("Bot blocked by user %d: %v", userID, err)

		if blockErr := h.userService.SetUserBlocked(ctx, userID, true); blockErr != nil {
			h.log.Errorf("Failed to mark user %d as blocked: %v", userID, blockErr)
		}

		return nil
	}

	return err
}

func (h *Handler) skipBlockedUser(user *model.User, action string) bool {
	if user.IsBlocked() {
		h.log.Debugf("Skipping %s to blocked user %d", action, user.ID)
		return true
	}
	return false
}

func sendWithUser[T any](
	h *Handler,
	ctx context.Context,
	user *model.User,
	action string,
	send func() (T, error),
) (T, error) {
	var zero T

	if h.skipBlockedUser(user, action) {
		return zero, nil
	}

	result, err := send()
	if handleErr := h.handleTelegramError(ctx, user.ID, err); handleErr != nil {
		return zero, handleErr
	}

	return result, nil
}

// sendSafe is the core send — use when user is already fetched to avoid a redundant DB lookup.
func (h *Handler) sendSafe(ctx context.Context, user *model.User, msg tgbotapi.Chattable) error {
	_, err := sendWithUser(h, ctx, user, "message", func() (tgbotapi.Message, error) {
		return h.bot.Send(msg)
	})
	return err
}

// sendMessageSafe fetches the user and delegates to sendSafe.
// Use sendSafe directly when the user is already at hand.
func (h *Handler) sendMessageSafe(ctx context.Context, chatID int64, msg tgbotapi.Chattable) error {
	user, err := h.userService.GetUserByID(ctx, chatID)
	if err != nil {
		return err
	}
	return h.sendSafe(ctx, user, msg)
}

func (h *Handler) sendMediaGroupSafe(ctx context.Context, user *model.User, config tgbotapi.MediaGroupConfig) ([]tgbotapi.Message, error) {
	return sendWithUser(h, ctx, user, "media group", func() ([]tgbotapi.Message, error) {
		return h.bot.SendMediaGroup(config)
	})
}

// sendMessageWithInlineKeyboardRowsSafeSilent sends a message with inline keyboard without notification.
func (h *Handler) sendMessageWithInlineKeyboardRowsSafeSilent(ctx context.Context, user *model.User, text string, buttonRows [][]tgbotapi.InlineKeyboardButton) (int64, error) {
	keyboard := tgbotapi.NewInlineKeyboardMarkup(buttonRows...)
	msg := tgbotapi.NewMessage(user.ID, text)
	msg.ReplyMarkup = keyboard
	msg.DisableNotification = true

	message, err := sendWithUser(h, ctx, user, "inline keyboard message", func() (tgbotapi.Message, error) {
		return h.bot.Send(msg)
	})
	if err != nil {
		return 0, err
	}

	return int64(message.MessageID), nil
}
