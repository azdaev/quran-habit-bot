package transport

import (
	"context"
	"fmt"
	"html"
	"strconv"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/pkg/heatmap"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func (h *Handler) handleStats(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID
	chatID := update.Message.Chat.ID

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}

	if h.statsService.IsRateLimited(userID) {
		return h.sendMessageWithKeyboard(ctx, chatID, localization.KeyRateLimitExceeded)
	}

	configured, reason := h.readingService.IsUserConfigured(user)
	if !configured {
		msg := tgbotapi.NewMessage(chatID, reason)
		msg.ReplyMarkup = h.createMainKeyboard(user.Language)
		return h.sendMessageSafe(ctx, chatID, msg)
	}

	imageData, stats, err := h.statsService.GenerateActivityHeatmap(ctx, userID, user.Language, user.PagesPerPrayer)
	if err != nil {
		h.log.Errorf("Failed to generate heatmap for user %d: %v", userID, err)
		return h.sendMessageWithKeyboard(ctx, chatID, localization.KeyErrorGeneratingStats)
	}

	if h.richEnabled {
		if err := h.sendRichStats(ctx, user, imageData, stats); err == nil {
			return nil
		} else {
			h.log.Warnf("stats: rich send failed for user %d, falling back to photo: %v", userID, err)
		}
	}

	photoConfig := tgbotapi.NewPhoto(chatID, tgbotapi.FileBytes{
		Name:  "activity_heatmap.png",
		Bytes: imageData,
	})
	photoConfig.Caption = h.statsCaption(user, stats)
	photoConfig.ParseMode = tgbotapi.ModeHTML
	photoConfig.ReplyMarkup = h.createMainKeyboard(user.Language)

	if _, err := h.bot.Send(photoConfig); err != nil {
		return fmt.Errorf("send photo: %w", err)
	}

	return nil
}

// statsCaption repeats the card's numbers as text, so they can be read from
// the chat list and copied without opening the image.
func (h *Handler) statsCaption(user *model.User, stats heatmap.SummaryStats) string {
	get := h.localizationService.GetMessage
	lang := user.Language

	lines := []string{
		get(lang, localization.KeyStatsLast30,
			stats.TotalPages, h.localizationService.PluralPage(lang, stats.TotalPages), stats.ActiveDays),
	}

	if stats.Streak >= 1 {
		lines = append(lines, h.formatStreakMessage(lang, stats.Streak))
	}

	_, surahName := h.readingService.GetSurahForPage(user.LastPage, lang)
	juz := h.readingService.GetJuzForPage(user.LastPage)
	lines = append(lines, get(lang, localization.KeyStatsPosition)+": "+
		get(lang, localization.KeyWeeklyPositionValue, user.LastPage, html.EscapeString(surahName), juz))

	allTime := get(lang, localization.KeyStatsAllTime,
		stats.TotalAllTime, h.localizationService.PluralPage(lang, stats.TotalAllTime))
	if stats.KhatmCount > 0 {
		allTime += get(lang, localization.KeyStatsKhatmSuffix, stats.KhatmCount)
	}
	lines = append(lines, allTime)

	caption := ""
	for i, line := range lines {
		if i > 0 {
			caption += "\n"
		}
		caption += line
	}
	return caption
}

// statsRows is the same numbers as statsCaption, as label/value pairs for the
// rich table.
func (h *Handler) statsRows(user *model.User, stats heatmap.SummaryStats) []tableRow {
	lang := user.Language
	get := h.localizationService.GetMessage

	rows := []tableRow{
		{get(lang, localization.KeyStatsRow30),
			fmt.Sprintf("%d %s", stats.TotalPages, h.localizationService.PluralPage(lang, stats.TotalPages))},
		{get(lang, localization.KeyStatsRowActive),
			fmt.Sprintf("%d / %d", stats.ActiveDays, stats.TotalDays)},
	}

	if stats.Streak >= 1 {
		rows = append(rows, tableRow{get(lang, localization.KeyWeeklyStreak),
			fmt.Sprintf("%d %s", stats.Streak, h.localizationService.PluralDay(lang, stats.Streak))})
	}

	_, surahName := h.readingService.GetSurahForPage(user.LastPage, lang)
	juz := h.readingService.GetJuzForPage(user.LastPage)
	rows = append(rows, tableRow{get(lang, localization.KeyStatsPosition),
		get(lang, localization.KeyWeeklyPositionValue, user.LastPage, surahName, juz)})

	rows = append(rows, tableRow{get(lang, localization.KeyStatsRowAllTime),
		fmt.Sprintf("%d %s", stats.TotalAllTime, h.localizationService.PluralPage(lang, stats.TotalAllTime))})

	if stats.KhatmCount > 0 {
		rows = append(rows, tableRow{get(lang, localization.KeyStatsRowKhatm), strconv.Itoa(stats.KhatmCount)})
	}

	return rows
}

// sendRichStats sends the heatmap and the numbers as one rich message: heading,
// the card, then a compact table. The card has no file_id (it is generated per
// request), so it is uploaded with the message via attach://.
func (h *Handler) sendRichStats(ctx context.Context, user *model.User, imageData []byte, stats heatmap.SummaryStats) error {
	body := "<h3>" + html.EscapeString(h.localizationService.GetMessage(user.Language, localization.KeyStatsTitle)) + "</h3>" +
		`<img src="tg://photo?id=heatmap"/>` +
		richTable(h.statsRows(user, stats))

	media := []richMedia{{ID: "heatmap", Media: richFile{Type: "photo", Media: "attach://heatmap"}}}
	files := []tgbotapi.RequestFile{{
		Name: "heatmap",
		Data: tgbotapi.FileBytes{Name: "activity_heatmap.png", Bytes: imageData},
	}}

	_, err := h.sendRichUpload(ctx, user, body, media, files, h.createMainKeyboard(user.Language), false)
	return err
}
