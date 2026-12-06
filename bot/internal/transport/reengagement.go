package transport

import (
	"context"
	"fmt"
	"html"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	// InactiveDaysThreshold is the number of days without reading to trigger re-engagement
	InactiveDaysThreshold = 7

	// ReengagementCooldownDays is the minimum gap between two re-engagement messages to the same user.
	// Without this we'd blast the same hadith every single day to anyone still inactive.
	ReengagementCooldownDays = 14
)

// RunReengagementJob runs the re-engagement check once daily at the specified hour
func (h *Handler) RunReengagementJob(ctx context.Context, runAtHour int) {
	for {
		now := time.Now()
		// Calculate next run time (today or tomorrow at runAtHour)
		nextRun := time.Date(now.Year(), now.Month(), now.Day(), runAtHour, 0, 0, 0, now.Location())
		if nextRun.Before(now) {
			nextRun = nextRun.Add(24 * time.Hour)
		}

		waitDuration := nextRun.Sub(now)
		h.log.Infof("Re-engagement job scheduled to run at %s (in %s)", nextRun.Format(time.RFC3339), waitDuration)

		select {
		case <-ctx.Done():
			h.log.Info("Re-engagement job stopped")
			return
		case <-time.After(waitDuration):
			if err := h.ProcessReengagement(ctx); err != nil {
				h.log.Errorf("Re-engagement job failed: %v", err)
			}
		}
	}
}

// ProcessReengagement finds inactive users and sends them re-engagement messages
func (h *Handler) ProcessReengagement(ctx context.Context) error {
	h.log.Info("Starting re-engagement processing")

	inactiveUsers, err := h.userService.GetInactiveUsers(ctx, InactiveDaysThreshold, ReengagementCooldownDays)
	if err != nil {
		return fmt.Errorf("get inactive users: %w", err)
	}

	h.log.Infof("Found %d inactive users (>%d days without reading)", len(inactiveUsers), InactiveDaysThreshold)

	successCount := 0
	for _, user := range inactiveUsers {
		if err := h.reengageUser(ctx, user); err != nil {
			h.log.Warnf("Failed to re-engage user %d: %v", user.ID, err)
			continue
		}
		successCount++
	}

	h.log.Infof("Re-engagement completed: %d/%d users processed successfully", successCount, len(inactiveUsers))
	return nil
}

// reengageUser sends the Aisha hadith about consistency and offers two options
func (h *Handler) reengageUser(ctx context.Context, user *model.User) error {
	// Do NOT reset settings upfront — let the user choose
	if err := h.sendReengagement(ctx, user, h.richEnabled); err != nil {
		return err
	}

	if err := h.userService.MarkReengagementSent(ctx, user.ID); err != nil {
		h.log.Warnf("reengageUser: failed to mark reengagement sent for user %d: %v", user.ID, err)
	}

	return nil
}

// sendReengagement sends the hadith as a pull quote in a rich message, or as
// plain paragraphs when rich is false or the rich send fails. The two buttons
// are the user's decision: start small, or keep the current settings.
func (h *Handler) sendReengagement(ctx context.Context, user *model.User, rich bool) error {
	get := h.localizationService.GetMessage
	lang := user.Language

	intro := get(lang, localization.KeyReengagementIntro)
	quote := get(lang, localization.KeyReengagementQuote)
	body := get(lang, localization.KeyReengagementBody, user.LastPage)

	gentleText := get(lang, localization.KeyButtonReengageGentle)
	continueText := get(lang, localization.KeyButtonReengageContinue, user.PagesPerPrayer)
	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(gentleText, "reengage_gentle")),
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(continueText, "reengage_continue")),
	)

	if rich {
		htmlBody := richParagraphs(intro) + "<aside>" + html.EscapeString(quote) + "</aside>" + richParagraphs(body)
		if _, err := h.sendRich(ctx, user, htmlBody, nil, keyboard, false); err == nil {
			return nil
		} else {
			h.log.Warnf("reengagement: rich send failed for user %d, falling back to text: %v", user.ID, err)
		}
	}

	msg := tgbotapi.NewMessage(user.ID, intro+"\n\n"+quote+"\n\n"+body)
	msg.ReplyMarkup = keyboard
	return h.sendSafe(ctx, user, msg)
}
