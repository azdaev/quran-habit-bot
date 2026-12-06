package transport

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (h *Handler) handleCallback(ctx context.Context, update tgbotapi.Update) error {
	userID := update.CallbackQuery.From.ID
	callbackData := update.CallbackQuery.Data

	// Every callback query routes through this switch, so answering here once —
	// before any handler work — clears the button's loading spinner for every
	// case, instead of each handler having to remember to do it individually.
	h.answerCallback(update.CallbackQuery.ID, callbackData)

	if err := h.userService.UnblockUserIfNeeded(ctx, userID); err != nil {
		h.log.Errorf("Failed to unblock user %d in callback: %v", userID, err)
	}

	switch {
	case strings.HasPrefix(callbackData, "onboard_"):
		return h.handleOnboardingCallback(ctx, update)
	case strings.HasPrefix(callbackData, "ramadan_"), strings.HasPrefix(callbackData, "broadcast_ramadan_"):
		return h.handleRamadanCallback(ctx, update)
	case strings.HasPrefix(callbackData, "broadcast_seg_"):
		return h.handleBroadcastSegmentCallback(ctx, update)
	case callbackData == "broadcast_confirm_yes", callbackData == "broadcast_confirm_no":
		return h.handleBroadcastConfirmCallback(ctx, update)
	case strings.HasPrefix(callbackData, "read_pages_"), strings.HasPrefix(callbackData, richCallbackPrefix+"read_pages_"):
		rich := strings.HasPrefix(callbackData, richCallbackPrefix)
		pagesReadStr := strings.TrimPrefix(strings.TrimPrefix(callbackData, richCallbackPrefix), "read_pages_")
		pagesRead, err := strconv.Atoi(pagesReadStr)
		if err != nil {
			return fmt.Errorf("invalid pages count in callback: %s", pagesReadStr)
		}
		return h.handleReadPagesConfirmed(ctx, update, pagesRead, rich)
	case callbackData == "confirm_read":
		return h.handleReadConfirmed(ctx, update)
	case callbackData == "reject_read":
		return h.handleRejectRead(update)
	case callbackData == "read_now":
		return h.handleReadNow(ctx, update)
	case callbackData == "read_keep":
		return h.handleReadKeep(ctx, update)
	case callbackData == "reengage_gentle":
		return h.handleReengageGentle(ctx, update)
	case callbackData == "reengage_continue":
		return h.handleReengageContinue(ctx, update)
	default:
		return fmt.Errorf("unknown callback data: %s", callbackData)
	}
}

func (h *Handler) handleReadPagesConfirmed(ctx context.Context, update tgbotapi.Update, pagesRead int, rich bool) error {
	userID := update.CallbackQuery.From.ID
	chatID := update.CallbackQuery.Message.Chat.ID

	// One confirmation per message. The buttons stay in the chat until this
	// finishes, so a second tap would record a second reading and advance the
	// position past pages the user never saw.
	if !h.confirmGuard.claim(chatID, int64(update.CallbackQuery.Message.MessageID)) {
		h.log.Debugf("handleReadPagesConfirmed: duplicate tap on message %d from user %d, ignored",
			update.CallbackQuery.Message.MessageID, userID)
		return nil
	}

	// Get user before confirming to capture prevLastPage
	prevUser, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		h.log.Errorf("handleReadPagesConfirmed: userService.GetUserByID (pre): %v", err)
		return err
	}
	prevLastPage := prevUser.LastPage

	newLastPage, circle, err := h.readingService.ConfirmReading(ctx, userID, pagesRead)
	if err != nil {
		h.log.Errorf("handleReadPagesConfirmed: readingService.ConfirmReading: %v", err)
		return err
	}

	h.settleConfirmation(update, prevUser, pagesRead, rich)

	if pagesRead > 0 {
		// Re-fetch user to get updated LastPage
		user, err := h.userService.GetUserByID(ctx, userID)
		if err != nil {
			h.log.Errorf("handleReadPagesConfirmed: userService.GetUserByID: %v", err)
			return err
		}

		// Settle a missed yesterday before rendering progress, so the streak in
		// that message already includes the day just paid back.
		repaired, err := h.readingService.TryRepairStreak(ctx, user)
		if err != nil {
			h.log.Warnf("handleReadPagesConfirmed: TryRepairStreak: %v", err)
		} else if repaired {
			if err := h.sendMessageWithKeyboard(ctx, chatID, localization.KeyStreakRepaired); err != nil {
				h.log.Errorf("handleReadPagesConfirmed: streak repaired message: %v", err)
			}
		}

		if err := h.sendReadingProgress(ctx, chatID, user, circle); err != nil {
			h.log.Errorf("handleReadPagesConfirmed: sendReadingProgress: %v", err)
			return err
		}

		// Check and send milestone announcements across all pages in range
		h.sendMilestoneAnnouncements(chatID, prevLastPage, newLastPage, user.Language)
	} else {
		if err := h.sendMessageWithKeyboard(ctx, chatID, localization.KeyNoPagesRead); err != nil {
			h.log.Errorf("handleReadPagesConfirmed: sendMessageWithKeyboard: %v", err)
			return err
		}
	}

	return nil
}

// noButtons is an empty inline keyboard: editing a message with it removes its buttons.
func noButtons() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}}
}

// clearButtons removes the inline keyboard from the message a callback came from.
func (h *Handler) clearButtons(update tgbotapi.Update, label string) {
	msg := update.CallbackQuery.Message
	if msg == nil {
		return
	}
	if _, err := h.bot.Request(tgbotapi.NewEditMessageReplyMarkup(msg.Chat.ID, msg.MessageID, noButtons())); err != nil {
		h.log.Warnf("%s: failed to clear buttons: %v", label, err)
	}
}

// settleConfirmation handles the message whose button was just tapped.
//
// A legacy document is deleted; a photo keeps its page and loses its buttons.
// A multi-page prompt keeps the pages in the chat: the plain button
// message is rewritten to «✓ 3 из 3», a rich message only loses its buttons
// (its pages live inside it, and re-rendering them needs the theme the
// message was sent with). «Пока нет» keeps the question and drops the buttons.
func (h *Handler) settleConfirmation(update tgbotapi.Update, user *model.User, pagesRead int, rich bool) {
	msg := update.CallbackQuery.Message
	if msg == nil {
		return
	}

	if msg.Document != nil {
		if _, err := h.bot.Request(tgbotapi.NewDeleteMessage(msg.Chat.ID, msg.MessageID)); err != nil {
			h.log.Warnf("settleConfirmation: failed to delete message: %v", err)
		}
		return
	}

	if rich || len(msg.Photo) > 0 || pagesRead == 0 {
		h.clearButtons(update, "settleConfirmation")
		return
	}

	pages := h.readingService.GetPagesToRead(user)
	line := h.localizationService.GetMessage(user.Language, localization.KeyReadConfirmed, pagesRead, len(pages))
	edit := tgbotapi.NewEditMessageText(msg.Chat.ID, msg.MessageID, h.pageContext(user, pages)+"\n\n"+line)
	markup := noButtons()
	edit.ReplyMarkup = &markup
	if _, err := h.bot.Request(edit); err != nil {
		h.log.Warnf("settleConfirmation: failed to edit button message: %v", err)
		h.clearButtons(update, "settleConfirmation")
	}
}

// sendMilestoneAnnouncements checks for surah, juz, and quarter milestones across all pages
// in the range (prevLastPage, newLastPage] to handle multi-page reads correctly.
func (h *Handler) sendMilestoneAnnouncements(chatID int64, prevLastPage, newLastPage int, language string) {
	quarterPages := map[int]string{
		151: "25%",
		302: "50%",
		453: "75%",
	}

	for page := prevLastPage + 1; page <= newLastPage; page++ {
		// Skip surah announcements in Juz 30 (pages 582+) — too many short surahs back-to-back.
		if page < 582 {
			if _, surahName := h.readingService.CheckSurahMilestone(page, language); surahName != "" {
				text := h.localizationService.GetMessage(language, localization.KeyMilestoneSurah, surahName)
				msg := tgbotapi.NewMessage(chatID, text)
				if _, err := h.bot.Send(msg); err != nil {
					h.log.Errorf("sendMilestoneAnnouncements: surah: %v", err)
				}
			}
		}

		if juzNum := h.readingService.CheckJuzMilestone(page); juzNum > 0 {
			text := h.localizationService.GetMessage(language, localization.KeyMilestoneJuz, juzNum)
			msg := tgbotapi.NewMessage(chatID, text)
			if _, err := h.bot.Send(msg); err != nil {
				h.log.Errorf("sendMilestoneAnnouncements: juz: %v", err)
			}
		}

		if pct, ok := quarterPages[page]; ok {
			text := h.localizationService.GetMessage(language, localization.KeyMilestoneQuarter, pct)
			msg := tgbotapi.NewMessage(chatID, text)
			if _, err := h.bot.Send(msg); err != nil {
				h.log.Errorf("sendMilestoneAnnouncements: quarter: %v", err)
			}
		}
	}
}

// answerCallback acknowledges a callback query so Telegram clears the button's
// loading spinner. label identifies the caller in the error log, since a failed
// answer never blocks the handler's actual work.
func (h *Handler) answerCallback(callbackID, label string) {
	callback := tgbotapi.NewCallback(callbackID, "")
	if _, err := h.bot.Request(callback); err != nil {
		h.log.Errorf("%s: failed to answer callback: %v", label, err)
	}
}

// handleReengageGentle resets to 1 page + Maghrib only, then sends reading flow
func (h *Handler) handleReengageGentle(ctx context.Context, update tgbotapi.Update) error {
	userID := update.CallbackQuery.From.ID

	// Reset to gentle settings: 1 page, Maghrib only
	if err := h.userService.ResetUserSettings(ctx, userID, 1, model.PrayerMaskMaghrib); err != nil {
		h.log.Errorf("handleReengageGentle: failed to reset settings: %v", err)
		return err
	}

	// The hadith stays in the chat; only the choice disappears.
	h.clearButtons(update, "handleReengageGentle")
	return h.sendNextPages(ctx, userID, update.CallbackQuery.Message.Chat.ID)
}

// handleReengageContinue keeps existing settings, just sends reading flow
func (h *Handler) handleReengageContinue(ctx context.Context, update tgbotapi.Update) error {
	h.clearButtons(update, "handleReengageContinue")
	return h.sendNextPages(ctx, update.CallbackQuery.From.ID, update.CallbackQuery.Message.Chat.ID)
}
