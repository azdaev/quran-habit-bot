package transport

import (
	"context"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (h *Handler) routeMessage(ctx context.Context, update tgbotapi.Update) error {
	text := update.Message.Text

	if text != "" && text[0] == '/' {
		return h.routeCommand(ctx, update, text)
	}

	switch text {
	case "📖 Читать", "📖 Read", "📖 O'qish":
		return h.handleRead(ctx, update)
	case "📊 Статистика", "📊 Statistics", "📊 Statistika":
		return h.handleStats(ctx, update)
	default:
		return h.handleStart(ctx, update)
	}
}
func (h *Handler) routeCommand(ctx context.Context, update tgbotapi.Update, command string) error {
	switch command {
	case "/start":
		return h.handleStart(ctx, update)
	case "/read":
		return h.handleRead(ctx, update)
	case "/stats":
		return h.handleStats(ctx, update)
	case "/scheduletasks":
		return h.handleScheduleTasks(ctx, update)
	case "/ramadan_start":
		return h.handleRamadanStart(ctx, update)
	case "/ramadan_end":
		return h.handleRamadanEnd(ctx, update)
	case "/broadcast":
		return h.handleBroadcastCommand(ctx, update)
	case "/richpreview":
		return h.handleRichPreview(ctx, update)
	default:
		return h.handleStart(ctx, update)
	}
}
