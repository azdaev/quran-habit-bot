package transport

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/jackc/pgx/v5"
)

func (h *Handler) HandleUpdate(update tgbotapi.Update) error {
	ctx, cancel := context.WithTimeout(context.Background(), ContextTimeout)
	defer cancel()

	if update.CallbackQuery != nil {
		return h.handleCallbackUpdate(ctx, update)
	}

	if update.Message != nil {
		return h.handleMessageUpdate(ctx, update)
	}

	return nil
}

func (h *Handler) handleCallbackUpdate(ctx context.Context, update tgbotapi.Update) error {
	user := update.CallbackQuery.From
	userID := user.ID

	if user.IsBot {
		h.log.Debugf("Ignoring callback from bot user: %d", userID)
		return nil
	}

	if err := h.userService.UnblockUserIfNeeded(ctx, userID); err != nil {
		h.log.Errorf("Failed to unblock user %d: %v", userID, err)
	}

	return h.handleCallback(ctx, update)
}

func (h *Handler) handleMessageUpdate(ctx context.Context, update tgbotapi.Update) error {
	if h.hasBroadcastSession(update.Message.From.ID) {
		return h.handleBroadcastText(ctx, update)
	}

	return h.handleMessage(ctx, update)
}

func (h *Handler) hasBroadcastSession(userID int64) bool {
	h.broadcastMu.RLock()
	defer h.broadcastMu.RUnlock()

	_, ok := h.broadcastSessions[userID]
	return ok
}

func (h *Handler) handleMessage(ctx context.Context, update tgbotapi.Update) error {
	user := update.Message.From
	userID := user.ID

	if user.IsBot {
		h.log.Debugf("Ignoring message from bot user: %d", userID)
		return nil
	}

	if isStartCommand(update.Message.Text) {
		return h.handleStart(ctx, update)
	}

	if h.onboardingService.IsOnboarding(userID) {
		return h.handleOnboardingMessage(ctx, update)
	}

	if err := h.userService.EnsureUserExistsAndUnblock(ctx, userID, ""); err != nil {
		return err
	}

	if update.Message.Text != "" {
		return h.routeMessage(ctx, update)
	}

	return nil
}

func isStartCommand(text string) bool {
	return text == "/start" || strings.HasPrefix(text, "/start ")
}

func (h *Handler) handleStart(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID
	chatID := update.Message.Chat.ID

	if err := h.userService.UnblockUserIfNeeded(ctx, userID); err != nil {
		h.log.Errorf("handleStart: failed to unblock user %d: %v", userID, err)
	}

	existingUser, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("handleStart: GetUserByID: %w", err)
		}

		if err := h.userService.EnsureUserExistsAndUnblock(ctx, userID, ""); err != nil {
			return fmt.Errorf("handleStart: EnsureUserExistsAndUnblock: %w", err)
		}

		if err := h.userService.SetUserActive(ctx, userID, false); err != nil {
			h.log.Errorf("handleStart: failed to deactivate new user %d: %v", userID, err)
		}

		return h.startOnboarding(userID, chatID)
	}

	return h.sendExistingUserStartMessage(ctx, existingUser)
}
