package transport

import (
	"context"
	"fmt"
	"html"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (h *Handler) handleRead(ctx context.Context, update tgbotapi.Update) error {
	return h.sendNextPages(ctx, update.Message.From.ID, update.Message.Chat.ID)
}

// sendNextPages sends the user's next reading with its confirmation buttons.
// Every «read now» entry point (/read, the reply button, inline buttons) ends here.
func (h *Handler) sendNextPages(ctx context.Context, userID, chatID int64) error {
	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("sendNextPages: userService.GetUserByID: %w", err)
	}

	configured, reason := h.readingService.IsUserConfigured(user)
	if !configured {
		return h.sendMessageWithKeyboard(ctx, chatID, reason)
	}

	confirmationText, buttons := h.getConfirmationMessageAndButtons(user)

	_, err = h.sendPagesToUserWithButtons(ctx, user, confirmationText, buttons, resolveTheme(user, h.currentPrayerForUser(ctx, user)))
	if err != nil {
		return fmt.Errorf("sendNextPages: sendPagesToUserWithButtons: %w", err)
	}

	return nil
}

// handleReadKeep is the «Читать» button on a message that should stay in the
// chat (the weekly summary): the buttons go, the message does not.
func (h *Handler) handleReadKeep(ctx context.Context, update tgbotapi.Update) error {
	h.clearButtons(update, "handleReadKeep")
	return h.sendNextPages(ctx, update.CallbackQuery.From.ID, update.CallbackQuery.Message.Chat.ID)
}

func (h *Handler) handleReadConfirmed(ctx context.Context, update tgbotapi.Update) error {
	userID := update.CallbackQuery.From.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		h.log.Errorf("handleReadConfirmed: userService.GetUserByID: %v", err)
		return err
	}

	return h.handleReadPagesConfirmed(ctx, update, user.PagesPerPrayer, false)
}

func (h *Handler) handleRejectRead(update tgbotapi.Update) error {
	deleteMsg := tgbotapi.NewDeleteMessage(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
	)
	if _, err := h.bot.Request(deleteMsg); err != nil {
		h.log.Errorf("handleRejectRead: bot.Request(deleteMsg): failed to delete message: %v", err)
		return err
	}

	return nil
}

// handleReadNow handles the re-engagement "Continue" button - sends next pages
func (h *Handler) handleReadNow(ctx context.Context, update tgbotapi.Update) error {
	userID := update.CallbackQuery.From.ID

	// Delete the re-engagement message
	deleteMsg := tgbotapi.NewDeleteMessage(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
	)
	if _, err := h.bot.Request(deleteMsg); err != nil {
		h.log.Warnf("handleReadNow: failed to delete message: %v", err)
		// Continue anyway
	}

	return h.sendNextPages(ctx, userID, update.CallbackQuery.Message.Chat.ID)
}

// repairOffer returns the make-up prompt for a user who missed yesterday, or
// "" when there is nothing to offer. A lookup failure is silent: a missing
// nudge is a far smaller harm than a broken reading prompt.
func (h *Handler) repairOffer(ctx context.Context, user *model.User) string {
	remaining, err := h.readingService.RepairPagesRemaining(ctx, user)
	if err != nil {
		h.log.Warnf("repairOffer: user %d: %v", user.ID, err)
		return ""
	}
	if remaining <= 0 {
		return ""
	}

	pageWord := h.localizationService.PluralPageAccusative(user.Language, remaining)
	return h.localizationService.GetMessage(user.Language, localization.KeyRepairOffer, remaining, pageWord)
}

// sendReadingProgress sends the achievement-first reading progress message
func (h *Handler) sendReadingProgress(ctx context.Context, chatID int64, user *model.User, circle reading.CircleEnd) error {
	// A closed circle and a completed khatm are different events: everyone who
	// onboarded mid-mushaf closes a partial circle first, and congratulating
	// them on a Quran they did not read cheapens the real thing.
	switch circle {
	case reading.CircleKhatm:
		message := h.localizationService.GetMessage(user.Language, localization.KeyQuranCompleted)
		msg := tgbotapi.NewMessage(chatID, message)
		msg.ReplyMarkup = h.createMainKeyboard(user.Language)
		return h.sendSafe(ctx, user, msg)
	case reading.CirclePartial:
		message := h.localizationService.GetMessage(user.Language, localization.KeyCircleClosed)
		msg := tgbotapi.NewMessage(chatID, message)
		msg.ReplyMarkup = h.createMainKeyboard(user.Language)
		return h.sendSafe(ctx, user, msg)
	}

	percentage := (user.LastPage * 100) / reading.TotalQuranPages

	_, surahName := h.readingService.GetSurahForPage(user.LastPage, user.Language)
	juz := h.readingService.GetJuzForPage(user.LastPage)

	nextMilestoneName, nextMilestonePages := h.readingService.GetNextMilestone(user.LastPage, user.Language)

	streak, err := h.readingService.GetUserStreak(ctx, user.ID)
	if err != nil {
		h.log.Warnf("sendReadingProgress: failed to get streak: %v", err)
	}

	msg := h.localizationService.GetMessage(user.Language, localization.KeyProgressHeader,
		user.LastPage, percentage, html.EscapeString(surahName), juz)

	if user.LastPage >= 582 && user.LastPage < reading.TotalQuranPages {
		pagesLeft := reading.TotalQuranPages - user.LastPage
		pageWord := h.localizationService.PluralPage(user.Language, pagesLeft)
		msg += h.localizationService.GetMessage(user.Language, localization.KeyProgressKhatmCountdown,
			pagesLeft, html.EscapeString(pageWord))
	} else if nextMilestoneName != "" && nextMilestonePages > 0 {
		pageWord := h.localizationService.PluralPageAccusative(user.Language, nextMilestonePages)
		msg += h.localizationService.GetMessage(user.Language, localization.KeyProgressMilestone,
			html.EscapeString(nextMilestoneName), nextMilestonePages, html.EscapeString(pageWord))
	}

	if streak >= 1 {
		msg += "\n\n" + h.formatStreakMessage(user.Language, streak)
		msg += h.getStreakMilestoneMessage(user.Language, streak)
	}

	// Send progress message with inline "Read more" button
	readMoreText := h.localizationService.GetMessage(user.Language, localization.KeyButtonReadMore)
	readMoreBtn := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(readMoreText, "read_now"),
		),
	)
	progressMsg := tgbotapi.NewMessage(chatID, msg)
	progressMsg.ReplyMarkup = readMoreBtn
	progressMsg.ParseMode = tgbotapi.ModeHTML
	return h.sendMessageSafe(ctx, chatID, progressMsg)
}
