package localization

import (
	"fmt"
)

type Service struct{}

func NewService() *Service {
	return &Service{}
}

func (s *Service) GetMessage(language, key string, args ...interface{}) string {
	lang := Language(language)
	var message string

	if msg, ok := LocaleMessages[lang][key]; ok {
		message = msg
	} else {
		// Fallback to English
		message = LocaleMessages[English][key]
	}

	if len(args) > 0 {
		message = fmt.Sprintf(message, args...)
	}
	return message
}

// PluralDay returns the localized word for "day" with correct plural form
func (s *Service) PluralDay(language string, count int) string {
	switch language {
	case "ru":
		return GetRussianPluralForm(count, "день", "дня", "дней")
	case "uz":
		return "kun"
	default:
		return "day"
	}
}

// PluralPage returns the localized word for "page" with correct plural form
func (s *Service) PluralPage(language string, count int) string {
	switch language {
	case "ru":
		return GetRussianPluralForm(count, "страница", "страницы", "страниц")
	case "uz":
		return "sahifa"
	default:
		if count == 1 {
			return "page"
		}
		return "pages"
	}
}

// PluralPageAccusative returns the page word in accusative case (RU). Use after prepositions
// like «через» that take accusative — «через 1 страницу», not «через 1 страница».
// Other languages fall back to PluralPage.
func (s *Service) PluralPageAccusative(language string, count int) string {
	if language == "ru" {
		return GetRussianPluralForm(count, "страницу", "страницы", "страниц")
	}
	return s.PluralPage(language, count)
}

func (s *Service) FormatMessageWithPlurals(language, key string, remainingPages, daysToComplete int) string {
	lang := Language(language)
	var messageTemplate string

	if msg, ok := LocaleMessages[lang][key]; ok {
		messageTemplate = msg
	} else {
		// Fallback to English
		messageTemplate = LocaleMessages[English][key]
	}

	// For Russian users, use the correct plural forms
	if language == "ru" {
		return FormatMessageWithRussianPlurals(messageTemplate, remainingPages, daysToComplete)
	}

	// For non-Russian users, use standard formatting
	return fmt.Sprintf(messageTemplate, remainingPages, daysToComplete)
}
