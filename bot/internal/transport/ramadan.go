package transport

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	ramadanBroadcastDelay = 100 * time.Millisecond // ~10 msg/sec, well under Telegram's 30/sec limit
)

// handleRamadanStart is the admin command /ramadan_start
// Shows preview of both RU and EN messages, then asks for confirmation to broadcast.
func (h *Handler) handleRamadanStart(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID

	if !h.isAdmin(userID) {
		h.log.Warnf("Ramadan start: access denied for user %d", userID)
		return h.sendMessage(ctx, userID, "❌ Access denied. Admin only command.")
	}

	// Get total user count
	users, err := h.userService.GetAllUsers(ctx)
	if err != nil {
		return h.sendMessage(ctx, userID, fmt.Sprintf("❌ Failed to get users: %v", err))
	}

	nonBlocked := 0
	for _, u := range users {
		if !u.IsBlocked() {
			nonBlocked++
		}
	}

	// Preview messages
	ruMsg := h.localizationService.GetMessage("ru", localization.KeyRamadanStart)
	enMsg := h.localizationService.GetMessage("en", localization.KeyRamadanStart)
	uzMsg := h.localizationService.GetMessage("uz", localization.KeyRamadanStart)

	preview := fmt.Sprintf("📋 Preview of Ramadan Start broadcast:\n\n"+
		"--- RU ---\n%s\n\n"+
		"--- EN ---\n%s\n\n"+
		"--- UZ ---\n%s\n\n"+
		"Total users: %d (non-blocked: %d)\n"+
		"Users with <4 pages/prayer will get the quick-apply button.\n"+
		"Users with ≥4 pages/prayer will get encouragement text.",
		ruMsg, enMsg, uzMsg, len(users), nonBlocked)

	if err := h.sendMessage(ctx, userID, preview); err != nil {
		return err
	}

	// Ask for confirmation
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Send to all", "broadcast_ramadan_start_yes"),
			tgbotapi.NewInlineKeyboardButtonData("❌ Cancel", "broadcast_cancel"),
		),
	)

	confirmMsg := tgbotapi.NewMessage(userID, fmt.Sprintf("Send Ramadan congratulation to %d users?", nonBlocked))
	confirmMsg.ReplyMarkup = keyboard
	_, err = h.bot.Send(confirmMsg)
	return err
}

// handleRamadanEnd is the admin command /ramadan_end
func (h *Handler) handleRamadanEnd(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID

	if !h.isAdmin(userID) {
		h.log.Warnf("Ramadan end: access denied for user %d", userID)
		return h.sendMessage(ctx, userID, "❌ Access denied. Admin only command.")
	}

	users, err := h.userService.GetAllUsers(ctx)
	if err != nil {
		return h.sendMessage(ctx, userID, fmt.Sprintf("❌ Failed to get users: %v", err))
	}

	nonBlocked := 0
	for _, u := range users {
		if !u.IsBlocked() {
			nonBlocked++
		}
	}

	ruMsg := h.localizationService.GetMessage("ru", localization.KeyRamadanEnd, 4)
	enMsg := h.localizationService.GetMessage("en", localization.KeyRamadanEnd, 4)
	uzMsg := h.localizationService.GetMessage("uz", localization.KeyRamadanEnd, 4)

	preview := fmt.Sprintf("📋 Preview of Ramadan End broadcast:\n\n"+
		"--- RU ---\n%s\n\n"+
		"--- EN ---\n%s\n\n"+
		"--- UZ ---\n%s\n\n"+
		"Total non-blocked users: %d\n"+
		"Each user will see their actual pages/prayer count.",
		ruMsg, enMsg, uzMsg, nonBlocked)

	if err := h.sendMessage(ctx, userID, preview); err != nil {
		return err
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Send to all", "broadcast_ramadan_end_yes"),
			tgbotapi.NewInlineKeyboardButtonData("❌ Cancel", "broadcast_cancel"),
		),
	)

	confirmMsg := tgbotapi.NewMessage(userID, fmt.Sprintf("Send Eid Mubarak message to %d users?", nonBlocked))
	confirmMsg.ReplyMarkup = keyboard
	_, err = h.bot.Send(confirmMsg)
	return err
}

// broadcastRamadanStart sends the Ramadan congratulation to all non-blocked users.
// Users with pages_per_prayer >= 4 get encouragement, others get the quick-apply button.
func (h *Handler) broadcastRamadanStart(ctx context.Context, adminID int64) {
	h.log.Info("Starting Ramadan start broadcast")

	users, err := h.userService.GetAllUsers(ctx)
	if err != nil {
		h.log.Errorf("Ramadan broadcast: failed to get users: %v", err)
		h.sendMessage(ctx, adminID, fmt.Sprintf("❌ Broadcast failed: %v", err))
		return
	}

	successCount := 0
	skipCount := 0

	for _, user := range users {
		if user.IsBlocked() {
			skipCount++
			continue
		}

		var text string
		var keyboard *tgbotapi.InlineKeyboardMarkup

		if user.PagesPerPrayer >= 4 {
			// Already on track — show encouragement, no button
			text = h.localizationService.GetMessage(user.Language, localization.KeyRamadanAlreadyOnTrack, user.PagesPerPrayer)
		} else {
			// Show congrats + quick-apply button
			text = h.localizationService.GetMessage(user.Language, localization.KeyRamadanStart)
			btnText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRamadanApply)
			kb := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonData(btnText, "ramadan_apply"),
				),
			)
			keyboard = &kb
		}

		msg := tgbotapi.NewMessage(user.ID, text)
		if keyboard != nil {
			msg.ReplyMarkup = keyboard
		}

		if err := h.sendMessageSafe(ctx, user.ID, msg); err != nil {
			h.log.Warnf("Ramadan broadcast: failed to send to user %d: %v", user.ID, err)
			continue
		}
		successCount++

		time.Sleep(ramadanBroadcastDelay)
	}

	h.log.Infof("Ramadan start broadcast completed: %d sent, %d skipped", successCount, skipCount)
	h.sendMessage(ctx, adminID, fmt.Sprintf("✅ Ramadan broadcast completed!\n\nSent: %d\nSkipped (blocked): %d", successCount, skipCount))
}

// broadcastRamadanEnd sends the end-of-Ramadan message to all non-blocked users.
func (h *Handler) broadcastRamadanEnd(ctx context.Context, adminID int64) {
	h.log.Info("Starting Ramadan end broadcast")

	users, err := h.userService.GetAllUsers(ctx)
	if err != nil {
		h.log.Errorf("Ramadan end broadcast: failed to get users: %v", err)
		h.sendMessage(ctx, adminID, fmt.Sprintf("❌ Broadcast failed: %v", err))
		return
	}

	successCount := 0
	skipCount := 0

	for _, user := range users {
		if user.IsBlocked() {
			skipCount++
			continue
		}

		text := h.localizationService.GetMessage(user.Language, localization.KeyRamadanEnd, user.PagesPerPrayer)

		continueText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRamadanContinue)
		changeText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRamadanChange)

		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData(continueText, "ramadan_end_continue"),
				tgbotapi.NewInlineKeyboardButtonData(changeText, "ramadan_end_change"),
			),
		)

		msg := tgbotapi.NewMessage(user.ID, text)
		msg.ReplyMarkup = keyboard

		if err := h.sendMessageSafe(ctx, user.ID, msg); err != nil {
			h.log.Warnf("Ramadan end broadcast: failed to send to user %d: %v", user.ID, err)
			continue
		}
		successCount++

		time.Sleep(ramadanBroadcastDelay)
	}

	h.log.Infof("Ramadan end broadcast completed: %d sent, %d skipped", successCount, skipCount)
	h.sendMessage(ctx, adminID, fmt.Sprintf("✅ Eid Mubarak broadcast completed!\n\nSent: %d\nSkipped (blocked): %d", successCount, skipCount))
}

// handleRamadanCallback routes all ramadan-related callback queries
func (h *Handler) handleRamadanCallback(ctx context.Context, update tgbotapi.Update) error {
	callbackData := update.CallbackQuery.Data
	userID := update.CallbackQuery.From.ID

	switch callbackData {
	// Admin broadcast confirmations
	case "broadcast_ramadan_start_yes":
		if !h.isAdmin(userID) {
			return nil
		}
		// Delete confirmation message
		h.deleteCallbackMessage(update)
		h.sendMessage(ctx, userID, "🔄 Broadcasting Ramadan message...")
		go h.broadcastRamadanStart(context.Background(), userID)
		return nil

	case "broadcast_ramadan_end_yes":
		if !h.isAdmin(userID) {
			return nil
		}
		h.deleteCallbackMessage(update)
		h.sendMessage(ctx, userID, "🔄 Broadcasting Eid Mubarak message...")
		go h.broadcastRamadanEnd(context.Background(), userID)
		return nil

	case "broadcast_cancel":
		if !h.isAdmin(userID) {
			return nil
		}
		h.deleteCallbackMessage(update)
		return h.sendMessage(ctx, userID, "❌ Broadcast cancelled.")

	// User callbacks
	case "ramadan_apply":
		return h.handleRamadanApply(ctx, update)

	case "ramadan_confirm_yes":
		return h.handleRamadanConfirmYes(ctx, update)

	case "ramadan_confirm_no":
		return h.handleRamadanConfirmNo(ctx, update)

	case "ramadan_end_continue":
		return h.handleRamadanEndContinue(ctx, update)

	case "ramadan_end_change":
		return h.handleRamadanEndChange(ctx, update)
	}

	return fmt.Errorf("unknown ramadan callback: %s", callbackData)
}

// handleRamadanApply shows confirmation before applying Ramadan settings
func (h *Handler) handleRamadanApply(ctx context.Context, update tgbotapi.Update) error {
	if update.CallbackQuery.Message == nil {
		return nil
	}
	userID := update.CallbackQuery.From.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	text := h.localizationService.GetMessage(user.Language, localization.KeyRamadanConfirm)
	yesText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRamadanConfirmYes)
	noText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRamadanConfirmNo)

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(yesText, "ramadan_confirm_yes"),
			tgbotapi.NewInlineKeyboardButtonData(noText, "ramadan_confirm_no"),
		),
	)

	// Edit the original message to show confirmation
	edit := tgbotapi.NewEditMessageTextAndMarkup(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
		text,
		keyboard,
	)
	_, err = h.bot.Send(edit)
	return err
}

// handleRamadanConfirmYes applies 4 pages/prayer, enables all 5 prayers, and reactivates notifications
func (h *Handler) handleRamadanConfirmYes(ctx context.Context, update tgbotapi.Update) error {
	if update.CallbackQuery.Message == nil {
		return nil
	}
	userID := update.CallbackQuery.From.ID

	// Set pages_per_prayer = 4 and enable all 5 prayers (the math is 4×5×30=600)
	if err := h.userService.ResetUserSettings(ctx, userID, 4, model.PrayerMaskAll); err != nil {
		h.log.Errorf("Ramadan confirm: failed to reset settings for user %d: %v", userID, err)
		return err
	}

	// Reactivate notifications
	if err := h.userService.SetUserActive(ctx, userID, true); err != nil {
		h.log.Errorf("Ramadan confirm: failed to activate user %d: %v", userID, err)
		return err
	}

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	text := h.localizationService.GetMessage(user.Language, localization.KeyRamadanApplied)

	// Edit message to show success (remove buttons)
	edit := tgbotapi.NewEditMessageText(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
		text,
	)
	_, err = h.bot.Send(edit)
	return err
}

// handleRamadanConfirmNo dismisses the Ramadan quick-apply
func (h *Handler) handleRamadanConfirmNo(ctx context.Context, update tgbotapi.Update) error {
	if update.CallbackQuery.Message == nil {
		return nil
	}
	userID := update.CallbackQuery.From.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	text := h.localizationService.GetMessage(user.Language, localization.KeyRamadanDismissed)

	edit := tgbotapi.NewEditMessageText(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
		text,
	)
	_, err = h.bot.Send(edit)
	return err
}

// handleRamadanEndContinue confirms user wants to keep their pace
func (h *Handler) handleRamadanEndContinue(ctx context.Context, update tgbotapi.Update) error {
	if update.CallbackQuery.Message == nil {
		return nil
	}
	userID := update.CallbackQuery.From.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	text := h.localizationService.GetMessage(user.Language, localization.KeyRamadanEndContinue)

	edit := tgbotapi.NewEditMessageText(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
		text,
	)
	_, err = h.bot.Send(edit)
	return err
}

// handleRamadanEndChange opens the settings WebApp
func (h *Handler) handleRamadanEndChange(ctx context.Context, update tgbotapi.Update) error {
	if update.CallbackQuery.Message == nil {
		return nil
	}
	userID := update.CallbackQuery.From.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	// Delete the Eid message
	h.deleteCallbackMessage(update)

	// Send existing user start message with the main keyboard (Settings lives there)
	return h.sendExistingUserStartMessage(ctx, user)
}

// deleteCallbackMessage deletes the message that contained the callback button
func (h *Handler) deleteCallbackMessage(update tgbotapi.Update) {
	if update.CallbackQuery.Message == nil {
		return
	}
	deleteMsg := tgbotapi.NewDeleteMessage(
		update.CallbackQuery.Message.Chat.ID,
		update.CallbackQuery.Message.MessageID,
	)
	if _, err := h.bot.Request(deleteMsg); err != nil {
		h.log.Errorf("Failed to delete callback message: %v", err)
	}
}
