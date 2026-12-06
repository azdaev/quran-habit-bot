package transport

import (
	"context"
	"fmt"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
)

func (h *Handler) loadPrayerNotificationUser(ctx context.Context, userID int64) (*model.User, error) {
	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("userService.GetUserByID: %w", err)
	}

	if user.IsBlocked() {
		h.log.Debugf("Skipping prayer notification for blocked user %d", userID)
		return nil, nil
	}

	return user, nil
}

func (h *Handler) ensurePrayerNotificationReady(ctx context.Context, user *model.User) (bool, error) {
	configured, reason := h.readingService.IsUserConfigured(user)
	if configured {
		return true, nil
	}

	if err := h.sendMessageLocalized(ctx, user.ID, reason); err != nil {
		return false, err
	}

	return false, nil
}

func (h *Handler) buildPrayerConfirmationText(ctx context.Context, user *model.User, prayerName string) string {
	confirmationText, _ := h.getConfirmationMessageAndButtons(user)
	if prayerName != "isha" {
		return confirmationText
	}

	summary, err := h.readingService.GetReadingSummary(ctx, user.ID)
	if err != nil || summary.CurrentStreak <= 0 {
		return confirmationText
	}

	if summary.TodayReadCount > 0 {
		return confirmationText
	}

	dayWord := h.localizationService.PluralDay(user.Language, summary.CurrentStreak)
	warning := h.localizationService.GetMessage(user.Language, localization.KeyStreakAtRisk, summary.CurrentStreak, dayWord)
	return warning + "\n\n" + confirmationText
}

func (h *Handler) sendPrayerReadingPrompt(ctx context.Context, user *model.User, prayerName string) error {
	_, buttons := h.getConfirmationMessageAndButtons(user)
	confirmationText := h.buildPrayerConfirmationText(ctx, user, prayerName)

	if _, err := h.sendPagesToUserWithButtons(ctx, user, confirmationText, buttons, resolveTheme(user, prayerName)); err != nil {
		return fmt.Errorf("sendPagesToUserWithButtons: %w", err)
	}

	return nil
}
