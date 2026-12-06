package transport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/azdaev/quran-habit-bot/internal/clients/geocoding"
	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/onboarding"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// startOnboarding begins the onboarding flow by sending the language picker.
func (h *Handler) startOnboarding(userID int64, chatID int64) error {
	h.onboardingService.Start(userID)
	return h.sendOnboardingLanguageStep(chatID)
}

// sendOnboardingLanguageStep sends the language selection inline keyboard.
// This message is shown in all languages since the user hasn't chosen yet.
func (h *Handler) sendOnboardingLanguageStep(chatID int64) error {
	text := "🇷🇺 Выберите язык / 🇬🇧 Choose language / 🇺🇿 Tilni tanlang:"

	buttons := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🇷🇺 Русский", "onboard_lang_ru"),
			tgbotapi.NewInlineKeyboardButtonData("🇬🇧 English", "onboard_lang_en"),
			tgbotapi.NewInlineKeyboardButtonData("🇺🇿 O'zbek", "onboard_lang_uz"),
		),
	)

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyMarkup = buttons
	_, err := h.bot.Send(msg)
	return err
}

// presetOnboardingCities are the curated city buttons shown during onboarding.
// They are known-good (already geocoded in the cities table), so selecting one
// must not depend on a live geocoding call.
var presetOnboardingCities = []string{"Грозный", "Москва", "Махачкала", "Казань", "Алматы"}

func isPresetOnboardingCity(city string) bool {
	return slices.Contains(presetOnboardingCities, city)
}

// cityValidationErrorText picks the user-facing message for a failed city check:
// «city not found» only when geocoding actually said so; any other failure
// (backend down, timeout) is not the user's fault and asks them to retry later.
func (h *Handler) cityValidationErrorText(language string, err error) string {
	key := localization.KeyOnboardCityCheckFail
	if errors.Is(err, geocoding.ErrCityNotFound) {
		key = localization.KeyOnboardCityNotFound
	}
	return h.localizationService.GetMessage(language, key)
}

// onboardingCityText is the intro and the city question in one message.
func (h *Handler) onboardingCityText(language string) string {
	return h.localizationService.GetMessage(language, localization.KeyOnboardIntro) +
		"\n\n" + h.localizationService.GetMessage(language, localization.KeyOnboardChooseCity)
}

func (h *Handler) cityKeyboard(language string) tgbotapi.InlineKeyboardMarkup {
	otherText := h.localizationService.GetMessage(language, localization.KeyButtonOther)

	cityButton := func(i int) tgbotapi.InlineKeyboardButton {
		return tgbotapi.NewInlineKeyboardButtonData(presetOnboardingCities[i], "onboard_city_"+presetOnboardingCities[i])
	}
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(cityButton(0), cityButton(1), cityButton(2)),
		tgbotapi.NewInlineKeyboardRow(
			cityButton(3),
			cityButton(4),
			tgbotapi.NewInlineKeyboardButtonData(otherText, "onboard_city_other"),
		),
	)
}

// sendOnboardingCityStep sends the intro + city picker as a new message. The
// normal path edits the language message into it instead; this is the fallback.
func (h *Handler) sendOnboardingCityStep(ctx context.Context, chatID int64, language string) error {
	msg := tgbotapi.NewMessage(chatID, h.onboardingCityText(language))
	msg.ReplyMarkup = h.cityKeyboard(language)
	return h.sendMessageSafe(ctx, chatID, msg)
}

// sendOnboardingPageStep asks for the page number, with «С начала» as a one-tap answer.
func (h *Handler) sendOnboardingPageStep(ctx context.Context, chatID int64, language string) error {
	text := h.localizationService.GetMessage(language, localization.KeyOnboardEnterPage)
	fromStart := h.localizationService.GetMessage(language, localization.KeyButtonFromStart)
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(fromStart, "onboard_page_1")),
	)
	return h.sendMessageSafe(ctx, chatID, msg)
}

// handleOnboardingCallback handles inline button clicks during onboarding.
func (h *Handler) handleOnboardingCallback(ctx context.Context, update tgbotapi.Update) error {
	userID := update.CallbackQuery.From.ID
	chatID := update.CallbackQuery.Message.Chat.ID
	data := update.CallbackQuery.Data

	state := h.onboardingService.GetState(userID)
	if state == nil {
		return nil
	}

	switch {
	case strings.HasPrefix(data, "onboard_lang_"):
		return h.handleOnboardingLanguageSelected(ctx, userID, chatID, update)
	case strings.HasPrefix(data, "onboard_city_"):
		return h.handleOnboardingCitySelected(ctx, userID, chatID, update)
	case data == "onboard_page_1":
		if state.Step != onboarding.StepPage {
			return nil
		}
		h.clearButtons(update, "onboarding: page step")
		return h.completeOnboarding(ctx, userID, chatID, state.Language, state.City, 1)
	default:
		return nil
	}
}

func (h *Handler) handleOnboardingLanguageSelected(ctx context.Context, userID, chatID int64, update tgbotapi.Update) error {
	lang := strings.TrimPrefix(update.CallbackQuery.Data, "onboard_lang_")
	if lang != "ru" && lang != "en" && lang != "uz" {
		return nil
	}

	h.onboardingService.SetLanguage(userID, lang)
	h.onboardingService.SetStep(userID, onboarding.StepCity)

	// The language picker becomes the intro + city picker in place, so the chat
	// holds one onboarding message per step instead of an orphaned «Выберите язык».
	edit := tgbotapi.NewEditMessageTextAndMarkup(chatID, update.CallbackQuery.Message.MessageID, h.onboardingCityText(lang), h.cityKeyboard(lang))
	if _, err := h.bot.Request(edit); err != nil {
		h.log.Warnf("onboarding: failed to edit language message into city step, sending a new one: %v", err)
		return h.sendOnboardingCityStep(ctx, chatID, lang)
	}
	return nil
}

func (h *Handler) handleOnboardingCitySelected(ctx context.Context, userID, chatID int64, update tgbotapi.Update) error {
	state := h.onboardingService.GetState(userID)
	if state == nil {
		return nil
	}

	city := strings.TrimPrefix(update.CallbackQuery.Data, "onboard_city_")

	// "Other" — ask for free text
	if city == "other" {
		h.onboardingService.SetStep(userID, onboarding.StepCityText)

		// Remove city picker buttons
		editMsg := tgbotapi.NewEditMessageReplyMarkup(chatID, update.CallbackQuery.Message.MessageID, tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}})
		if _, err := h.bot.Request(editMsg); err != nil {
			h.log.Debugf("onboarding: failed to remove city buttons: %v", err)
		}

		text := h.localizationService.GetMessage(state.Language, localization.KeyOnboardTypeCity)
		msg := tgbotapi.NewMessage(chatID, text)
		return h.sendMessageSafe(ctx, chatID, msg)
	}

	// Preset buttons are curated and known-good — don't let a geocoding outage
	// dead-end onboarding. Anything else (forged callback data) still validates.
	if !isPresetOnboardingCity(city) {
		if err := h.prayerService.ValidateCity(city); err != nil {
			h.log.Errorf("onboarding: city validation failed for %q: %v", city, err)
			return h.sendMessage(ctx, chatID, h.cityValidationErrorText(state.Language, err))
		}
	}

	h.onboardingService.SetCity(userID, city)
	h.onboardingService.SetStep(userID, onboarding.StepPage)

	// Remove city picker buttons
	editMsg := tgbotapi.NewEditMessageReplyMarkup(chatID, update.CallbackQuery.Message.MessageID, tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}})
	if _, err := h.bot.Request(editMsg); err != nil {
		h.log.Debugf("onboarding: failed to remove city buttons: %v", err)
	}

	return h.sendOnboardingPageStep(ctx, chatID, state.Language)
}

// handleOnboardingMessage handles free text input during onboarding (city name or page number).
func (h *Handler) handleOnboardingMessage(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID
	chatID := update.Message.Chat.ID
	text := strings.TrimSpace(update.Message.Text)

	state := h.onboardingService.GetState(userID)
	if state == nil {
		return nil
	}

	switch state.Step {
	case onboarding.StepCityText:
		return h.handleOnboardingCityText(ctx, userID, chatID, text, state)
	case onboarding.StepPage:
		return h.handleOnboardingPageText(ctx, userID, chatID, text, state)
	default:
		// User is at a button step but sent text — ignore
		return nil
	}
}

func (h *Handler) handleOnboardingCityText(ctx context.Context, userID, chatID int64, text string, state *onboarding.State) error {
	if text == "" {
		return nil
	}

	// Validate city
	if err := h.prayerService.ValidateCity(text); err != nil {
		h.log.Infof("onboarding: city validation failed for user %d: %q: %v", userID, text, err)
		return h.sendMessage(ctx, chatID, h.cityValidationErrorText(state.Language, err))
	}

	h.onboardingService.SetCity(userID, text)
	h.onboardingService.SetStep(userID, onboarding.StepPage)

	return h.sendOnboardingPageStep(ctx, chatID, state.Language)
}

func (h *Handler) handleOnboardingPageText(ctx context.Context, userID, chatID int64, text string, state *onboarding.State) error {
	page, err := strconv.Atoi(text)
	if err != nil || page < reading.MinPageNumber || page > reading.MaxPageNumber {
		errText := h.localizationService.GetMessage(state.Language, localization.KeyOnboardInvalidPage)
		return h.sendMessage(ctx, chatID, errText)
	}

	return h.completeOnboarding(ctx, userID, chatID, state.Language, state.City, page)
}

// completeOnboarding saves all settings, sends the completion message, and triggers the first reading task.
func (h *Handler) completeOnboarding(ctx context.Context, userID, chatID int64, language, city string, lastPage int) error {
	// Save all onboarding settings in one query
	if err := h.userService.CompleteOnboarding(ctx, userID, language, city, lastPage); err != nil {
		h.log.Errorf("onboarding: CompleteOnboarding failed for user %d: %v", userID, err)
		return err
	}

	// Remove from onboarding state
	h.onboardingService.Complete(userID)

	// The completion message carries the main reply keyboard, so a new user has
	// Read, Stats and Settings from their very first reading on.
	msg := tgbotapi.NewMessage(chatID, h.localizationService.GetMessage(language, localization.KeyOnboardComplete))
	msg.ReplyMarkup = h.createMainKeyboard(language)

	if err := h.sendMessageSafe(ctx, chatID, msg); err != nil {
		h.log.Errorf("onboarding: failed to send complete message: %v", err)
	}

	// Send first reading task immediately
	h.log.Infof("onboarding: sending first reading task to user %d", userID)
	if err := h.HandlePrayerTime(ctx, userID); err != nil {
		h.log.Errorf("onboarding: failed to send first reading task to user %d: %v", userID, err)
		// Don't return error — onboarding is complete even if first task fails
	}

	return nil
}

// sendExistingUserStartMessage is /start for a user who already onboarded: one
// message with where they are and the main keyboard under it.
func (h *Handler) sendExistingUserStartMessage(ctx context.Context, user *model.User) error {
	page := max(user.LastPage, reading.MinPageNumber)
	_, surahName := h.readingService.GetSurahForPage(page, user.Language)

	msg := tgbotapi.NewMessage(user.ID, h.localizationService.GetMessage(user.Language, localization.KeyExistingUserStart, page, surahName))
	msg.ReplyMarkup = h.createMainKeyboard(user.Language)

	if err := h.sendSafe(ctx, user, msg); err != nil {
		return fmt.Errorf("sendExistingUserStartMessage: %w", err)
	}
	return nil
}
