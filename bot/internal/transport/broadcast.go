package transport

import (
	"context"
	"fmt"

	"github.com/azdaev/quran-habit-bot/internal/service/broadcast"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (h *Handler) handleBroadcastCommand(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID

	if !h.isAdmin(userID) {
		return nil
	}

	text := "Выберите, каким пользователям отправить сообщение:"
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("1️⃣ Всем пользователям", broadcast.CallbackAll),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("2️⃣ Пользователям без указанного города", broadcast.CallbackNoCity),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("3️⃣ Пользователям, не читавшим 30 дней и более", broadcast.CallbackInactive30d),
		),
	)

	msg := tgbotapi.NewMessage(userID, text)
	msg.ReplyMarkup = keyboard

	return h.sendMessageSafe(ctx, userID, msg)
}

func (h *Handler) handleBroadcastSegmentCallback(ctx context.Context, update tgbotapi.Update) error {
	cb := update.CallbackQuery
	userID := cb.From.ID

	seg, ok := h.broadcastService.SegmentFromCallbackData(cb.Data)
	if !ok {
		return nil
	}

	h.broadcastMu.Lock()
	h.broadcastSessions[userID] = &broadcastSession{Segment: seg}
	h.broadcastMu.Unlock()

	h.deleteCallbackMessage(update)

	prompt := "Отправьте текст сообщения, которое нужно разослать выбранной группе пользователей."
	return h.sendMessage(ctx, userID, prompt)
}

func (h *Handler) handleBroadcastText(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID

	if !h.isAdmin(userID) {
		h.broadcastMu.Lock()
		delete(h.broadcastSessions, userID)
		h.broadcastMu.Unlock()
		return nil
	}

	h.broadcastMu.RLock()
	session, ok := h.broadcastSessions[userID]
	h.broadcastMu.RUnlock()
	if !ok {
		return nil
	}

	// TODO: validate text length (Telegram limit is 4096 chars) and add session TTL expiration
	text := update.Message.Text
	session.Text = text

	recipientIDs, err := h.broadcastService.GetRecipientIDs(ctx, session.Segment)
	if err != nil {
		h.log.Errorf("Broadcast: failed to get recipients: %v", err)
		h.broadcastMu.Lock()
		delete(h.broadcastSessions, userID)
		h.broadcastMu.Unlock()
		return h.sendMessage(ctx, userID, fmt.Sprintf("❌ Не удалось получить список получателей: %v", err))
	}

	if len(recipientIDs) == 0 {
		h.broadcastMu.Lock()
		delete(h.broadcastSessions, userID)
		h.broadcastMu.Unlock()
		return h.sendMessage(ctx, userID, "ℹ️ Для выбранного сегмента нет получателей.")
	}

	session.RecipientIDs = recipientIDs

	confirmText := fmt.Sprintf("Сегмент: %s\n\nТекст рассылки:\n%s", session.Segment.HumanName(), text)
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Отправить", broadcast.CallbackConfirmYes),
			tgbotapi.NewInlineKeyboardButtonData("❌ Отмена", broadcast.CallbackConfirmNo),
		),
	)
	msg := tgbotapi.NewMessage(userID, confirmText)
	msg.ReplyMarkup = keyboard
	return h.sendMessageSafe(ctx, userID, msg)
}

func (h *Handler) handleBroadcastConfirmCallback(ctx context.Context, update tgbotapi.Update) error {
	cb := update.CallbackQuery
	userID := cb.From.ID

	h.broadcastMu.RLock()
	session, ok := h.broadcastSessions[userID]
	h.broadcastMu.RUnlock()
	if !ok || len(session.RecipientIDs) == 0 {
		h.deleteCallbackMessage(update)
		_ = h.sendMessage(ctx, userID, "ℹ️ Сессия рассылки истекла или отменена.")
		return nil
	}

	switch cb.Data {
	case broadcast.CallbackConfirmYes:
		h.deleteCallbackMessage(update)
		if err := h.broadcastService.EnqueueBroadcast(ctx, session.RecipientIDs, session.Text); err != nil {
			h.log.Errorf("Broadcast: failed to enqueue: %v", err)
			_ = h.sendMessage(ctx, userID, fmt.Sprintf("❌ Не удалось поставить рассылку в очередь: %v", err))
		} else {
			_ = h.sendMessage(ctx, userID, fmt.Sprintf("✅ В очередь добавлено %d сообщений. Они будут отправлены в течение нескольких минут.", len(session.RecipientIDs)))
		}
	case broadcast.CallbackConfirmNo:
		h.deleteCallbackMessage(update)
		_ = h.sendMessage(ctx, userID, "❌ Рассылка отменена.")
	}

	h.broadcastMu.Lock()
	delete(h.broadcastSessions, userID)
	h.broadcastMu.Unlock()
	return nil
}
