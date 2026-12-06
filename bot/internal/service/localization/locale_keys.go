package localization

import "fmt"

// Language represents supported languages
type Language string

const (
	English Language = "en"
	Russian Language = "ru"
	Uzbek   Language = "uz"
)

// GetRussianPluralForm returns the correct form of a Russian word based on the number
// form1 - singular form (1 страница)
// form2 - genitive plural for 2-4 (2 страницы)
// form5 - genitive plural for 5+ (5 страниц)
func GetRussianPluralForm(number int, form1, form2, form5 string) string {
	mod10 := number % 10
	mod100 := number % 100

	// Special case for 11-19
	if mod100 >= 11 && mod100 <= 19 {
		return form5
	}

	// For numbers ending with 1 (except 11)
	if mod10 == 1 {
		return form1
	}

	// For numbers ending with 2, 3, 4 (except 12-14)
	if mod10 >= 2 && mod10 <= 4 {
		return form2
	}

	// For all other cases
	return form5
}

// FormatMessageWithRussianPlurals formats a message with Russian plural forms
// It replaces placeholders with the correct plural forms based on the numbers
func FormatMessageWithRussianPlurals(message string, pagesCount int, daysCount int) string {
	pagesWord := GetRussianPluralForm(pagesCount, "страница", "страницы", "страниц")
	daysWord := GetRussianPluralForm(daysCount, "день", "дня", "дней")

	// Replace placeholders with numbers and correct word forms
	return fmt.Sprintf(message, pagesCount, pagesWord, daysCount, daysWord)
}

// Locale keys as constants for type safety and IDE autocompletion
const (
	// Welcome and basic messages
	KeyWelcomeMessage = "welcome_message"

	// Error and confirmation
	KeyReadPagesConfirmation      = "read_pages_confirmation"
	KeyReadSinglePageConfirmation = "read_single_page_confirmation"

	// Success messages
	KeyCongratulations = "congratulations"

	// Reading progress with /read command
	KeyReadingProgress               = "reading_progress"
	KeyReadingProgressWithMilestones = "reading_progress_with_milestones"
	KeyQuranCompleted                = "quran_completed"
	KeyCircleClosed                  = "circle_closed"
	KeyRepairOffer                   = "repair_offer"
	KeyStreakRepaired                = "streak_repaired"

	// Stats messages
	KeyRateLimitExceeded      = "rate_limit_exceeded"
	KeyErrorGeneratingStats   = "error_generating_stats"
	KeyActivityHeatmapCaption = "activity_heatmap_caption"

	// Streak
	KeyStreakMessage = "streak_message"

	// Re-engagement (args for body: lastPage)
	KeyReengagementMessage = "reengagement_message"
	KeyReengagementIntro   = "reengagement_intro"
	KeyReengagementQuote   = "reengagement_quote"
	KeyReengagementBody    = "reengagement_body"

	// Onboarding
	KeyOnboardIntro          = "onboard_intro"
	KeyOnboardChooseLanguage = "onboard_choose_language"
	KeyOnboardChooseCity     = "onboard_choose_city"
	KeyOnboardTypeCity       = "onboard_type_city"
	KeyOnboardCityNotFound   = "onboard_city_not_found"
	KeyOnboardCityCheckFail  = "onboard_city_check_fail"
	KeyOnboardEnterPage      = "onboard_enter_page"
	KeyOnboardInvalidPage    = "onboard_invalid_page"
	KeyOnboardComplete       = "onboard_complete"
	KeyExistingUserStart     = "existing_user_start" // args: lastPage, surahName

	// UI Button labels
	KeyButtonYes              = "button_yes"
	KeyButtonNo               = "button_no"
	KeyButtonAll              = "button_all" // args: pagesCount
	KeyButtonNoneRead         = "button_none_read"
	KeyButtonFromStart        = "button_from_start"
	KeyButtonRead             = "button_read"
	KeyButtonStats            = "button_stats"
	KeyButtonReadMore         = "button_read_more"
	KeyButtonOther            = "button_other"
	KeyButtonSettings         = "button_settings"
	KeyButtonReengageGentle   = "button_reengage_gentle"
	KeyButtonReengageContinue = "button_reengage_continue" // args: pagesPerPrayer

	// Reading progress. Caller must set ParseMode=ModeHTML (RU format contains <b> tags).
	// Args: lastPage, percentage, surahName, juz
	KeyProgressHeader = "progress_header"
	// Progress milestone line (args: milestoneName, pagesCount, pageWord)
	KeyProgressMilestone = "progress_milestone"
	// Khatm countdown line, shown in juz 30 instead of milestone (args: pagesLeft, pageWord)
	KeyProgressKhatmCountdown = "progress_khatm_countdown"
	// No pages read motivation
	KeyNoPagesRead = "no_pages_read_message"

	// How many pages prompt (no args) and the line that replaces the buttons (args: read, total)
	KeyHowManyPages  = "how_many_pages"
	KeyReadConfirmed = "read_confirmed"

	// Streak messages
	KeyStreakDayOne    = "streak_day_one"
	KeyStreakDays      = "streak_days"      // args: count, dayWord
	KeyStreakMilestone = "streak_milestone" // args: count, dayWord
	KeyStreakAtRisk    = "streak_at_risk"   // args: count, dayWord

	// Juz label (args: juzNum)
	KeyJuzLabel = "juz_label"

	// Milestone celebrations
	KeyMilestoneSurah   = "milestone_surah"   // args: surahName
	KeyMilestoneJuz     = "milestone_juz"     // args: juzNum
	KeyMilestoneQuarter = "milestone_quarter" // args: percentage

	// /stats caption. Caller must set ParseMode=ModeHTML (<b> tags).
	KeyStatsLast30      = "stats_last30"       // args: pages, pageWord, activeDays
	KeyStatsPosition    = "stats_position"     // prefix before KeyWeeklyPositionValue
	KeyStatsAllTime     = "stats_all_time"     // args: pages, pageWord
	KeyStatsKhatmSuffix = "stats_khatm_suffix" // args: khatmCount

	// /stats rich table: title and row labels. Streak reuses KeyWeeklyStreak
	// and the position row reuses KeyStatsPosition + KeyWeeklyPositionValue.
	KeyStatsTitle      = "stats_title"
	KeyStatsRow30      = "stats_row_30"
	KeyStatsRowActive  = "stats_row_active"
	KeyStatsRowAllTime = "stats_row_all_time"
	KeyStatsRowKhatm   = "stats_row_khatm"

	// Weekly summary: title and table rows
	KeyWeeklyTitle         = "weekly_title"
	KeyWeeklyRead          = "weekly_read"
	KeyWeeklyStreak        = "weekly_streak"
	KeyWeeklyPosition      = "weekly_position"
	KeyWeeklyPositionValue = "weekly_position_value" // args: lastPage, surahName, juz

	// Daily summaries
	KeyDailySummaryComplete = "daily_summary_complete" // args: pagesReadToday, pageWord, surahName, lastPage, juz
	KeyDailySummaryPartial  = "daily_summary_partial"  // args: pagesReadToday, totalExpected, pageWord

	// Ramadan
	KeyRamadanStart          = "ramadan_start"            // no args
	KeyRamadanAlreadyOnTrack = "ramadan_already_on_track" // args: pagesPerPrayer
	KeyRamadanConfirm        = "ramadan_confirm"          // no args
	KeyRamadanApplied        = "ramadan_applied"          // no args
	KeyRamadanDismissed      = "ramadan_dismissed"        // no args
	KeyRamadanEnd            = "ramadan_end"              // args: pagesPerPrayer
	KeyRamadanEndContinue    = "ramadan_end_continue"     // no args

	// Ramadan buttons
	KeyButtonRamadanApply      = "button_ramadan_apply"       // no args
	KeyButtonRamadanConfirmYes = "button_ramadan_confirm_yes" // no args
	KeyButtonRamadanConfirmNo  = "button_ramadan_confirm_no"  // no args
	KeyButtonRamadanContinue   = "button_ramadan_continue"    // no args
	KeyButtonRamadanChange     = "button_ramadan_change"      // no args
)

// LocaleMessages contains all localized messages
var LocaleMessages = map[Language]map[string]string{
	English: {
		KeyWelcomeMessage: `Welcome! I am a bot that helps you maintain a habit of reading Quran after prayers.

I will send you Quran pages after each prayer according to your city's prayer schedule. To get started, please set your city in the settings using the button below.

Use the "📖 Read" button to get your next pages.`,
		KeyReadPagesConfirmation:         "Have you read the pages?",
		KeyReadSinglePageConfirmation:    "Did you read the page?",
		KeyCongratulations:               "Congratulations! You've finished reading the Quran. Now let's start over. Tap the Read button to continue.",
		KeyReadingProgress:               "There are %d pages left. At current settings this will take %d days. To go to the next pages right now, press /read",
		KeyReadingProgressWithMilestones: "There are %d pages left. At current settings this will take %d days.\n\nUntil next Surah: %d pages\nUntil next Juz: %d pages\n\nTo go to the next pages right now, press /read",
		KeyQuranCompleted:                "Congratulations on completing your Khatm! May Allah accept it.\n\nTo start over - press /read",
		KeyCircleClosed:                  "You have reached the last page — starting again from page 1.\n\nTo continue right now, press /read",
		KeyRepairOffer:                   "🤲 Yesterday slipped by. Read %d more %s today and yesterday counts as done — your streak stays whole.",
		KeyStreakRepaired:                "🤲 Yesterday is made up. Your streak continues.",
		KeyRateLimitExceeded:             "You can only request statistics once per hour. Please try again later.",
		KeyErrorGeneratingStats:          "Sorry, there was an error generating your statistics. Please try again later.",
		KeyActivityHeatmapCaption:        "📊 Your reading activity for the last 30 days",

		KeyStreakMessage:       "🔥 %d %s streak",
		KeyReengagementMessage: "We miss you! 📖\n\nYou were on page %d. We've made it easier — just 1 page, 3 times a day.\n\nReady to continue?",
		KeyReengagementIntro:   "Aisha (may Allah be pleased with her) said:",
		KeyReengagementQuote:   "\"The deed most beloved to the Messenger of Allah ﷺ was the one done consistently\"",
		KeyReengagementBody:    "You stopped at page %d. 1 page every day is better than 7 on Monday.\n\nHow would you like to continue?",

		// UI Buttons
		KeyButtonYes:              "Yes",
		KeyButtonNo:               "No",
		KeyButtonAll:              "All %d",
		KeyButtonNoneRead:         "Not yet",
		KeyButtonFromStart:        "From the start",
		KeyButtonRead:             "📖 Read",
		KeyButtonStats:            "📊 Statistics",
		KeyButtonReadMore:         "📖 Read more",
		KeyButtonOther:            "Other",
		KeyButtonSettings:         "⚙️ Settings",
		KeyButtonReengageGentle:   "1 page after Maghrib",
		KeyButtonReengageContinue: "Keep %d pages per prayer",

		// Reading progress
		KeyProgressHeader:         "Page %d of 604 (%d%%)\n\n<b>Surah %s · Juz %d</b>",
		KeyProgressMilestone:      "\nNext milestone: %s in %d %s",
		KeyProgressKhatmCountdown: "\n%d %s until you complete the Quran",
		KeyHowManyPages:           "How many pages did you read?",
		KeyReadConfirmed:          "✓ %d of %d",
		KeyNoPagesRead:            "No worries. Next time, try to read at least a little. Every page counts 🤲",

		// Streak
		KeyStreakDayOne:    "🔥 Day 1 — every journey starts here",
		KeyStreakDays:      "🔥 %d %s streak",
		KeyStreakMilestone: "\n🎉 %d %s in a row. Keep it up",
		KeyStreakAtRisk:    "⚠️ Your %d-%s streak is at risk!",

		// Juz label
		KeyJuzLabel: "Juz %d",

		// Milestones
		KeyMilestoneSurah:   "You're starting Surah %s!",
		KeyMilestoneJuz:     "Juz %d begins!",
		KeyMilestoneQuarter: "🏆 %s of the Quran completed! Keep going!",

		// /stats caption
		KeyStatsLast30:      "Last 30 days: <b>%d %s</b> · <b>%d</b> active days",
		KeyStatsPosition:    "Current position",
		KeyStatsAllTime:     "All time: <b>%d %s</b>",
		KeyStatsKhatmSuffix: " · khatm: <b>%d</b>",

		// /stats rich table
		KeyStatsTitle:      "Statistics",
		KeyStatsRow30:      "Last 30 days",
		KeyStatsRowActive:  "Active days",
		KeyStatsRowAllTime: "All time",
		KeyStatsRowKhatm:   "Khatm",

		// Weekly summary
		KeyWeeklyTitle:         "Your week",
		KeyWeeklyRead:          "Read",
		KeyWeeklyStreak:        "Streak",
		KeyWeeklyPosition:      "Position",
		KeyWeeklyPositionValue: "p. %d · %s · Juz %d",

		// Daily summaries
		KeyDailySummaryComplete: "📊 Today: %d %s read\nNext: %s · page %d · Juz %d",
		KeyDailySummaryPartial:  "📊 Today: %d of %d %s — great progress!",

		KeyOnboardIntro:          "📖 This bot reminds you to read the Quran after prayer. We'll start small: 1 page after Maghrib. You can choose more in settings.",
		KeyOnboardChooseLanguage: "Choose your language:",
		KeyOnboardChooseCity:     "Which city are you in? Prayer times depend on it.",
		KeyOnboardTypeCity:       "Type your city name:",
		KeyOnboardCityNotFound:   "City not found. Please try again:",
		KeyOnboardCityCheckFail:  "Couldn't verify the city right now. Please try again in a minute:",
		KeyOnboardEnterPage:      "What page are you on? Send a number from 1 to 604.",
		KeyOnboardInvalidPage:    "Please enter a number from 1 to 604.",
		KeyOnboardComplete:       "All set. I'll send 1 page every evening after Maghrib. It's below.",
		KeyExistingUserStart:     "You're on page %d, Surah %s.\n\nChoose an option below.",

		// Ramadan
		KeyRamadanStart:          "🌙 Congratulations on the arrival of the month of Ramadan!\n\nDid you know you can complete the entire Quran this month?\n\n📖 4 pages × 5 prayers × 30 days = 600 pages\n\nJust 4 pages after each prayer!",
		KeyRamadanAlreadyOnTrack: "🌙 Congratulations on the arrival of the month of Ramadan!\n\nDid you know you can complete the entire Quran this month?\n\n📖 4 pages × 5 prayers × 30 days = 600 pages\n\nYou're already reading %d pages per prayer — keep it up! 💪",
		KeyRamadanConfirm:        "Set 4 pages per prayer for Ramadan?\n\nNotifications will also be enabled.",
		KeyRamadanApplied:        "Done! 4 pages per prayer. Don't give up.",
		KeyRamadanDismissed:      "Okay, you can change settings anytime.",
		KeyRamadanEnd:            "🎉 Eid Mubarak!\n\nCongratulations on completing Ramadan!\n\nDuring Ramadan you were reading %d pages per prayer. Would you like to continue at this pace or adjust your settings?",
		KeyRamadanEndContinue:    "Great! Keep going at this pace. May Allah accept your deeds! 🤲",

		// Ramadan buttons
		KeyButtonRamadanApply:      "Apply setting",
		KeyButtonRamadanConfirmYes: "✅ Yes",
		KeyButtonRamadanConfirmNo:  "❌ No",
		KeyButtonRamadanContinue:   "Continue",
		KeyButtonRamadanChange:     "Change settings",
	},
	Russian: {
		KeyWelcomeMessage: `Привет! Я бот, который помогает вам поддерживать привычку чтения Корана после молитв.

Я буду отправлять вам страницы из Корана после каждой молитвы по расписанию вашего города. Чтобы начать, укажите ваш город в настройках, используя кнопку ниже.

Используйте кнопку "📖 Читать" чтобы получить следующие страницы.`,
		KeyReadPagesConfirmation:         "Вы прочитали страницы?",
		KeyReadSinglePageConfirmation:    "Вы прочитали страницу?",
		KeyCongratulations:               "Поздравляем! Вы закончили чтение Корана. Теперь давайте начнем сначала. Нажмите кнопку Читать, чтобы продолжить.",
		KeyReadingProgress:               "Осталось %d %s. При текущих настройках это займет %d %s. Чтобы перейти к следующим страницам прямо сейчас, нажмите /read",
		KeyReadingProgressWithMilestones: "Осталось %d %s. При текущих настройках это займет %d %s.\n\nДо следующей суры: %d %s\nДо следующего джуза: %d %s\n\nЧтобы перейти к следующим страницам прямо сейчас, нажмите /read",
		KeyQuranCompleted:                "Поздравляем с завершением хатма! Пусть Аллах примет.\n\nЧтобы начать заново - нажмите /read",
		KeyCircleClosed:                  "Вы дошли до последней страницы — начинаем снова с первой.\n\nЧтобы продолжить прямо сейчас, нажмите /read",
		KeyRepairOffer:                   "🤲 Вчера день пропущен. Прочитайте сегодня ещё %d %s — и вчерашний день зачтётся, серия не прервётся.",
		KeyStreakRepaired:                "🤲 Вчерашний день возмещён. Серия продолжается.",
		KeyRateLimitExceeded:             "Вы можете запрашивать статистику только раз в час. Попробуйте позже.",
		KeyErrorGeneratingStats:          "Извините, произошла ошибка при генерации статистики. Попробуйте позже.",
		KeyActivityHeatmapCaption:        "📊 Ваша активность чтения за последние 30 дней",

		KeyStreakMessage:       "🔥 %d %s подряд",
		KeyReengagementMessage: "Мы скучаем! 📖\n\nВы были на странице %d. Мы упростили — всего 1 страница, 3 раза в день.\n\nГотовы продолжить?",
		KeyReengagementIntro:   "Сообщается, что Аиша (да будет доволен ею Аллах) сказала:",
		KeyReengagementQuote:   "«Самым любимым для Посланника Аллаха ﷺ было то деяние, которое совершается с постоянством»",
		KeyReengagementBody:    "Вы остановились на странице %d. 1 страница каждый день лучше, чем 7 в понедельник.\n\nКак продолжим?",

		// UI Buttons
		KeyButtonYes:              "Да",
		KeyButtonNo:               "Нет",
		KeyButtonAll:              "Все %d",
		KeyButtonNoneRead:         "Пока нет",
		KeyButtonFromStart:        "С начала",
		KeyButtonRead:             "📖 Читать",
		KeyButtonStats:            "📊 Статистика",
		KeyButtonReadMore:         "📖 Читать ещё",
		KeyButtonOther:            "Другой",
		KeyButtonSettings:         "⚙️ Настройки",
		KeyButtonReengageGentle:   "1 страница после Магриба",
		KeyButtonReengageContinue: "По %d стр. после намаза",

		// Reading progress
		KeyProgressHeader:         "Страница %d из 604 (%d%%)\n\n<b>Сура %s · Джуз %d</b>",
		KeyProgressMilestone:      "\n%s через %d %s",
		KeyProgressKhatmCountdown: "\nДо завершения Корана: %d %s",
		KeyHowManyPages:           "Сколько страниц вы прочитали?",
		KeyReadConfirmed:          "✓ %d из %d",
		KeyNoPagesRead:            "Ничего страшного. В следующий раз попробуйте прочитать хотя бы немного. Каждая страница важна 🤲",

		// Streak
		KeyStreakDayOne:    "🔥 1 день — каждый путь начинается с первого шага",
		KeyStreakDays:      "🔥 %d %s подряд",
		KeyStreakMilestone: "\n🎉 %d %s подряд. Так держать",
		KeyStreakAtRisk:    "⚠️ Ваша серия в %d %s под угрозой!",

		// Juz label
		KeyJuzLabel: "Джуз %d",

		// Milestones
		KeyMilestoneSurah:   "Вы начинаете суру %s!",
		KeyMilestoneJuz:     "Джуз %d начинается!",
		KeyMilestoneQuarter: "🏆 %s Корана пройдено! Продолжайте!",

		// /stats caption
		KeyStatsLast30:      "За 30 дней: <b>%d %s</b> · <b>%d</b> активных дней",
		KeyStatsPosition:    "Сейчас",
		KeyStatsAllTime:     "За всё время: <b>%d %s</b>",
		KeyStatsKhatmSuffix: " · хатм: <b>%d</b>",

		// /stats rich table
		KeyStatsTitle:      "Статистика",
		KeyStatsRow30:      "Последние 30 дней",
		KeyStatsRowActive:  "Активные дни",
		KeyStatsRowAllTime: "За всё время",
		KeyStatsRowKhatm:   "Хатм",

		// Weekly summary
		KeyWeeklyTitle:         "Итоги недели",
		KeyWeeklyRead:          "Прочитано",
		KeyWeeklyStreak:        "Серия",
		KeyWeeklyPosition:      "Позиция",
		KeyWeeklyPositionValue: "стр. %d · %s · джуз %d",

		// Daily summaries
		KeyDailySummaryComplete: "📊 Сегодня: %d %s прочитано\nДалее: %s · стр. %d · Джуз %d",
		KeyDailySummaryPartial:  "📊 Сегодня: %d из %d %s — отличный прогресс!",

		KeyOnboardIntro:          "📖 Бот напоминает читать Коран после намаза. Начнём с малого: 1 страница после Магриба. Больше можно выбрать в настройках.",
		KeyOnboardChooseLanguage: "Выберите язык:",
		KeyOnboardChooseCity:     "В каком вы городе? По нему рассчитывается время намаза.",
		KeyOnboardTypeCity:       "Введите название вашего города:",
		KeyOnboardCityNotFound:   "Город не найден. Попробуйте ещё раз:",
		KeyOnboardCityCheckFail:  "Не получилось проверить город. Попробуйте ещё раз через минуту:",
		KeyOnboardEnterPage:      "На какой вы странице? Отправьте число от 1 до 604.",
		KeyOnboardInvalidPage:    "Введите число от 1 до 604.",
		KeyOnboardComplete:       "Готово. Каждый вечер после Магриба буду присылать 1 страницу. Она уже ниже.",
		KeyExistingUserStart:     "Сейчас: страница %d, сура %s.\n\nВыберите действие ниже.",

		// Ramadan
		KeyRamadanStart:          "🌙 Поздравляем с наступлением месяца Рамадан!\n\nЗнаете ли вы, что можете прочитать весь Коран за этот месяц?\n\n📖 4 страницы × 5 молитв × 30 дней = 600 страниц\n\nВсего 4 страницы после каждой молитвы!",
		KeyRamadanAlreadyOnTrack: "🌙 Поздравляем с наступлением месяца Рамадан!\n\nЗнаете ли вы, что можете прочитать весь Коран за этот месяц?\n\n📖 4 страницы × 5 молитв × 30 дней = 600 страниц\n\nВы уже читаете %d стр. за молитву — так держать! 💪",
		KeyRamadanConfirm:        "Установить 4 страницы за молитву для Рамадана?\n\nУведомления также будут включены.",
		KeyRamadanApplied:        "Готово! 4 страницы за молитву. Не сдавайтесь.",
		KeyRamadanDismissed:      "Хорошо, вы можете изменить настройки в любое время.",
		KeyRamadanEnd:            "🎉 Ид Мубарак!\n\nПоздравляем с завершением Рамадана!\n\nВо время Рамадана вы читали %d стр. за молитву. Хотите продолжить в том же темпе или изменить настройки?",
		KeyRamadanEndContinue:    "Отлично! Продолжайте в том же темпе. Пусть Аллах примет ваши деяния! 🤲",

		// Ramadan buttons
		KeyButtonRamadanApply:      "Установить настройку",
		KeyButtonRamadanConfirmYes: "✅ Да",
		KeyButtonRamadanConfirmNo:  "❌ Нет",
		KeyButtonRamadanContinue:   "Продолжить",
		KeyButtonRamadanChange:     "Изменить настройки",
	},
	Uzbek: {
		KeyWelcomeMessage: `Salom! Men namozlardan keyin Qur'on o'qish odatini saqlashga yordam beradigan botman.

Men shaharingiz namoz jadvaliga ko'ra har bir namozdan keyin Qur'on sahifalarini yuboraman. Boshlash uchun, quyidagi tugma orqali sozlamalarda shahringizni belgilang.

Keyingi sahifalarni olish uchun "📖 O'qish" tugmasidan foydalaning.`,
		KeyReadPagesConfirmation:         "Sahifalarni o'qidingizmi?",
		KeyReadSinglePageConfirmation:    "Sahifani o'qidingizmi?",
		KeyCongratulations:               "Tabriklaymiz! Siz Qur'on o'qishni yakunladingiz. Endi qaytadan boshlaymiz. Davom etish uchun O'qish tugmasini bosing.",
		KeyReadingProgress:               "Yana %d %s qoldi. Joriy sozlamalarda bu %d %s vaqt oladi. Keyingi sahifalarga hozir o'tish uchun /read tugmasini bosing",
		KeyReadingProgressWithMilestones: "Yana %d %s qoldi. Joriy sozlamalarda bu %d %s vaqt oladi.\n\nKeyingi suragacha: %d %s\nKeyingi juzgacha: %d %s\n\nKeyingi sahifalarga hozir o'tish uchun /read tugmasini bosing",
		KeyQuranCompleted:                "Xatmni yakunlaganingiz bilan tabriklaymiz! Alloh qabul qilsin.\n\nQaytadan boshlash uchun — /read buyrug'ini bosing",
		KeyCircleClosed:                  "Siz oxirgi sahifaga yetdingiz — yana birinchi sahifadan boshlaymiz.\n\nHozir davom etish uchun — /read buyrug'ini bosing",
		KeyRepairOffer:                   "🤲 Kecha kun o'tkazib yuborildi. Bugun yana %d %s o'qing — kechagi kun hisobga olinadi, seriya uzilmaydi.",
		KeyStreakRepaired:                "🤲 Kechagi kun qoplandi. Seriya davom etmoqda.",
		KeyRateLimitExceeded:             "Statistikani faqat soatiga bir marta so'rashingiz mumkin. Keyinroq urinib ko'ring.",
		KeyErrorGeneratingStats:          "Kechirasiz, statistikani yaratishda xatolik yuz berdi. Keyinroq urinib ko'ring.",
		KeyActivityHeatmapCaption:        "📊 So'nggi 30 kun ichidagi o'qish faolligingiz",

		KeyStreakMessage:       "🔥 %d %s ketma-ket",
		KeyReengagementMessage: "Sizni sog'indik! 📖\n\n%d-sahifada edingiz. Biz osonlashtirdik — kuniga 3 marta 1 sahifa.\n\nDavom etishga tayyormisiz?",
		KeyReengagementIntro:   "Oisha (Alloh undan rozi bo'lsin) aytdilar:",
		KeyReengagementQuote:   "«Rasululloh ﷺ uchun eng sevimli amal doimiy bajarilgan amal edi»",
		KeyReengagementBody:    "Siz %d-sahifada to'xtagansiz. Har kuni 1 sahifa o'qish dushanba kuni 7 sahifa o'qishdan yaxshiroq.\n\nQanday davom etamiz?",

		// UI Buttons
		KeyButtonYes:              "Ha",
		KeyButtonNo:               "Yo'q",
		KeyButtonAll:              "Barchasi %d",
		KeyButtonNoneRead:         "Hali yo'q",
		KeyButtonFromStart:        "Boshidan",
		KeyButtonRead:             "📖 O'qish",
		KeyButtonStats:            "📊 Statistika",
		KeyButtonReadMore:         "📖 Yana o'qish",
		KeyButtonOther:            "Boshqa",
		KeyButtonSettings:         "⚙️ Sozlamalar",
		KeyButtonReengageGentle:   "Shomdan keyin 1 sahifa",
		KeyButtonReengageContinue: "Har namozda %d sahifa",

		// Reading progress
		KeyProgressHeader:         "%d-sahifa / 604 (%d%%)\n\n<b>Sura %s · Juz %d</b>",
		KeyProgressMilestone:      "\nKeyingi marra: %s — %d %s",
		KeyProgressKhatmCountdown: "\nQur'onni tugatishga: %d %s",
		KeyHowManyPages:           "Necha sahifa o'qidingiz?",
		KeyReadConfirmed:          "✓ %d / %d",
		KeyNoPagesRead:            "Hechqisi yo'q. Keyingi safar ozgina bo'lsa ham o'qishga harakat qiling. Har bir sahifa muhim 🤲",

		// Streak
		KeyStreakDayOne:    "🔥 1 kun — har bir yo'l birinchi qadamdan boshlanadi",
		KeyStreakDays:      "🔥 %d %s ketma-ket",
		KeyStreakMilestone: "\n🎉 %d %s ketma-ket. Shu ruhda davom eting",
		KeyStreakAtRisk:    "⚠️ %d %s ketma-ketligingiz xavf ostida!",

		// Juz label
		KeyJuzLabel: "%d-juz",

		// Milestones
		KeyMilestoneSurah:   "%s surasi boshlanmoqda!",
		KeyMilestoneJuz:     "%d-juz boshlanmoqda!",
		KeyMilestoneQuarter: "🏆 Qur'onning %s o'qildi! Davom eting!",

		// /stats caption
		KeyStatsLast30:      "30 kunda: <b>%d %s</b> · <b>%d</b> faol kun",
		KeyStatsPosition:    "Hozir",
		KeyStatsAllTime:     "Jami: <b>%d %s</b>",
		KeyStatsKhatmSuffix: " · xatm: <b>%d</b>",

		// /stats rich table
		KeyStatsTitle:      "Statistika",
		KeyStatsRow30:      "So'nggi 30 kun",
		KeyStatsRowActive:  "Faol kunlar",
		KeyStatsRowAllTime: "Jami",
		KeyStatsRowKhatm:   "Xatm",

		// Weekly summary
		KeyWeeklyTitle:         "Hafta yakunlari",
		KeyWeeklyRead:          "O'qildi",
		KeyWeeklyStreak:        "Ketma-ket",
		KeyWeeklyPosition:      "Hozirgi joy",
		KeyWeeklyPositionValue: "%d-sahifa · %s · %d-juz",

		// Daily summaries
		KeyDailySummaryComplete: "📊 Bugun: %d %s o'qildi\nKeyingi: %s · %d-sahifa · Juz %d",
		KeyDailySummaryPartial:  "📊 Bugun: %d dan %d %s — ajoyib natija!",

		KeyOnboardIntro:          "📖 Bu bot namozdan keyin Qur'on o'qishni eslatadi. Kichikdan boshlaymiz: Shom namozidan keyin 1 sahifa. Ko'proq sahifani sozlamalarda tanlashingiz mumkin.",
		KeyOnboardChooseLanguage: "Tilni tanlang:",
		KeyOnboardChooseCity:     "Qaysi shahardasiz? Namoz vaqtlari shunga qarab hisoblanadi.",
		KeyOnboardTypeCity:       "Shahringiz nomini yozing:",
		KeyOnboardCityNotFound:   "Shahar topilmadi. Qaytadan urinib ko'ring:",
		KeyOnboardCityCheckFail:  "Shaharni hozir tekshirib bo'lmadi. Bir daqiqadan so'ng qaytadan urinib ko'ring:",
		KeyOnboardEnterPage:      "Nechanchi sahifadasiz? 1 dan 604 gacha son yuboring.",
		KeyOnboardInvalidPage:    "1 dan 604 gacha son kiriting.",
		KeyOnboardComplete:       "Tayyor. Har kuni Shom namozidan keyin 1 sahifa yuboraman. U quyida.",
		KeyExistingUserStart:     "Hozir: %d-sahifa, %s surasi.\n\nQuyidagi tugmalardan birini tanlang.",

		// Ramadan
		KeyRamadanStart:          "🌙 Ramazon oyi boshlanishi bilan tabriklaymiz!\n\nShu oy ichida butun Qur'onni o'qib tugatish mumkinligini bilasizmi?\n\n📖 4 sahifa × 5 namoz × 30 kun = 600 sahifa\n\nHar namozdan keyin atigi 4 sahifa!",
		KeyRamadanAlreadyOnTrack: "🌙 Ramazon oyi boshlanishi bilan tabriklaymiz!\n\nShu oy ichida butun Qur'onni o'qib tugatish mumkinligini bilasizmi?\n\n📖 4 sahifa × 5 namoz × 30 kun = 600 sahifa\n\nSiz allaqachon har namozda %d sahifa o'qiyapsiz — shu ruhda davom eting! 💪",
		KeyRamadanConfirm:        "Ramazon uchun har namozda 4 sahifa o'rnatilsinmi?\n\nBildirishnomalar ham yoqiladi.",
		KeyRamadanApplied:        "Tayyor! Har namozda 4 sahifa. Bardosh bering.",
		KeyRamadanDismissed:      "Yaxshi, sozlamalarni istalgan vaqtda o'zgartirishingiz mumkin.",
		KeyRamadanEnd:            "🎉 Hayit Muborak!\n\nRamazonni yakunlaganingiz bilan tabriklaymiz!\n\nRamazon davomida har namozda %d sahifa o'qidingiz. Shu tezlikda davom etmoqchimisiz yoki sozlamalarni o'zgartirmoqchimisiz?",
		KeyRamadanEndContinue:    "Ajoyib! Shu tezlikda davom eting. Alloh amallaringizni qabul qilsin! 🤲",

		// Ramadan buttons
		KeyButtonRamadanApply:      "Sozlamani o'rnatish",
		KeyButtonRamadanConfirmYes: "✅ Ha",
		KeyButtonRamadanConfirmNo:  "❌ Yo'q",
		KeyButtonRamadanContinue:   "Davom etish",
		KeyButtonRamadanChange:     "Sozlamalarni o'zgartirish",
	},
}
