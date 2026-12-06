package transport

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// RunWeeklySummaryJob runs the weekly summary job at the specified weekday and hour
func (h *Handler) RunWeeklySummaryJob(ctx context.Context, weekday time.Weekday, hour int) {
	for {
		now := time.Now()
		// Calculate next run time
		nextRun := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())

		// Find next occurrence of the target weekday
		daysUntil := int(weekday - nextRun.Weekday())
		if daysUntil < 0 {
			daysUntil += 7
		}
		if daysUntil == 0 && nextRun.Before(now) {
			daysUntil = 7
		}
		nextRun = nextRun.Add(time.Duration(daysUntil) * 24 * time.Hour)

		waitDuration := nextRun.Sub(now)
		h.log.Infof("Weekly summary job scheduled to run at %s (in %s)", nextRun.Format(time.RFC3339), waitDuration)

		select {
		case <-ctx.Done():
			h.log.Info("Weekly summary job stopped")
			return
		case <-time.After(waitDuration):
			if err := h.processWeeklySummary(ctx); err != nil {
				h.log.Errorf("Weekly summary job failed: %v", err)
			}
		}
	}
}

func (h *Handler) processWeeklySummary(ctx context.Context) error {
	h.log.Info("Starting weekly summary processing")

	users, err := h.userService.GetAllUsers(ctx)
	if err != nil {
		return fmt.Errorf("get active users: %w", err)
	}

	successCount := 0
	for _, user := range users {
		if user.IsBlocked() || !user.IsActive {
			continue
		}

		summary, err := h.readingService.GetReadingSummary(ctx, user.ID)
		if err != nil {
			h.log.Warnf("Weekly summary: failed to get reading summary for user %d: %v", user.ID, err)
			continue
		}

		// Skip users who didn't read anything this week
		if summary.WeeklyPagesRead == 0 {
			continue
		}

		if err := h.sendWeeklySummary(ctx, user, summary, h.richEnabled); err != nil {
			h.log.Warnf("Weekly summary: failed to send to user %d: %v", user.ID, err)
			continue
		}
		successCount++
	}

	h.log.Infof("Weekly summary completed: %d users notified", successCount)
	return nil
}

// tableRow is one label/value line of a summary. Rendered as a compact table
// in a rich message and as «label: value» lines in the plain fallback.
type tableRow struct{ label, value string }

func (h *Handler) weeklySummaryRows(user *model.User, summary *reading.ReadingSummary) []tableRow {
	lang := user.Language
	get := h.localizationService.GetMessage

	rows := []tableRow{{
		get(lang, localization.KeyWeeklyRead),
		fmt.Sprintf("%d %s", summary.WeeklyPagesRead, h.localizationService.PluralPage(lang, summary.WeeklyPagesRead)),
	}}

	if summary.CurrentStreak > 0 {
		rows = append(rows, tableRow{
			get(lang, localization.KeyWeeklyStreak),
			fmt.Sprintf("%d %s", summary.CurrentStreak, h.localizationService.PluralDay(lang, summary.CurrentStreak)),
		})
	}

	_, surahName := h.readingService.GetSurahForPage(user.LastPage, lang)
	juz := h.readingService.GetJuzForPage(user.LastPage)
	rows = append(rows, tableRow{
		get(lang, localization.KeyWeeklyPosition),
		get(lang, localization.KeyWeeklyPositionValue, user.LastPage, surahName, juz),
	})

	return rows
}

// weeklyMilestoneLine is the «Джуз 6 через 21 страницу» line, or "".
func (h *Handler) weeklyMilestoneLine(user *model.User) string {
	name, pages := h.readingService.GetNextMilestone(user.LastPage, user.Language)
	if name == "" || pages <= 0 {
		return ""
	}
	pageWord := h.localizationService.PluralPageAccusative(user.Language, pages)
	return strings.TrimSpace(h.localizationService.GetMessage(user.Language, localization.KeyProgressMilestone, name, pages, pageWord))
}

func richTable(rows []tableRow) string {
	var b strings.Builder
	b.WriteString("<table compact>")
	for _, r := range rows {
		fmt.Fprintf(&b, "<tr><td>%s</td><td><b>%s</b></td></tr>", html.EscapeString(r.label), html.EscapeString(r.value))
	}
	b.WriteString("</table>")
	return b.String()
}

func plainTable(rows []tableRow) string {
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = fmt.Sprintf("%s: <b>%s</b>", html.EscapeString(r.label), html.EscapeString(r.value))
	}
	return strings.Join(lines, "\n")
}

// sendWeeklySummary sends the week's numbers as a rich table when rich is
// true, and as bold-labelled lines otherwise. A failed rich send falls back to
// the plain message, so a client that cannot render rich messages still gets
// the numbers.
func (h *Handler) sendWeeklySummary(ctx context.Context, user *model.User, summary *reading.ReadingSummary, rich bool) error {
	title := h.localizationService.GetMessage(user.Language, localization.KeyWeeklyTitle)
	rows := h.weeklySummaryRows(user, summary)
	milestone := h.weeklyMilestoneLine(user)
	readText := h.localizationService.GetMessage(user.Language, localization.KeyButtonRead)
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(readText, "read_keep")),
	)

	if rich {
		body := "<h3>" + html.EscapeString(title) + "</h3>" + richTable(rows)
		if milestone != "" {
			body += "<footer>" + html.EscapeString(milestone) + "</footer>"
		}
		if _, err := h.sendRich(ctx, user, body, nil, keyboard, true); err == nil {
			return nil
		} else {
			h.log.Warnf("weekly summary: rich send failed for user %d, falling back to text: %v", user.ID, err)
		}
	}

	text := "<b>" + html.EscapeString(title) + "</b>\n\n" + plainTable(rows)
	if milestone != "" {
		text += "\n" + html.EscapeString(milestone)
	}
	msg := tgbotapi.NewMessage(user.ID, text)
	msg.ParseMode = tgbotapi.ModeHTML
	msg.ReplyMarkup = keyboard
	msg.DisableNotification = true
	return h.sendSafe(ctx, user, msg)
}
