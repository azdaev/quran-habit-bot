/**
 * When the reader finishes the mushaf at their current pace.
 *
 * Kept out of the component so the date arithmetic — which has a year boundary,
 * three date formats and a "already finished" case — can be tested without
 * rendering anything.
 */

export const TOTAL_PAGES = 604;

export type Language = 'ru' | 'en' | 'uz';

const MONTHS: Record<Language, string[]> = {
	en: ['January', 'February', 'March', 'April', 'May', 'June',
		'July', 'August', 'September', 'October', 'November', 'December'],
	uz: ['yanvar', 'fevral', 'mart', 'aprel', 'may', 'iyun',
		'iyul', 'avgust', 'sentabr', 'oktabr', 'noyabr', 'dekabr'],
	ru: ['января', 'февраля', 'марта', 'апреля', 'мая', 'июня',
		'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря']
};

export interface CompletionInput {
	currentPage: number;
	pagesPerPrayer: number;
	enabledPrayerCount: number;
	language: Language;
	/** Prefix shown before the date, e.g. "закончите". */
	prefix: string;
	/** Text shown when there is nothing left to read. */
	completedText: string;
	/** Injected so tests are not tied to the day they run on. */
	today?: Date;
}

/** Pages the reader gets through in a day at their current settings. */
export function pagesPerDay(pagesPerPrayer: number, enabledPrayerCount: number): number {
	// No prayers enabled would divide by zero and push the finish date to
	// infinity; fall back to a single prayer's worth.
	const prayers = enabledPrayerCount > 0 ? enabledPrayerCount : 5;
	return pagesPerPrayer * prayers;
}

export function completionText(input: CompletionInput): string {
	const { currentPage, pagesPerPrayer, enabledPrayerCount, language, prefix, completedText } = input;
	const today = input.today ?? new Date();

	// currentPage is the NEXT page to read, not the last one read, so it counts
	// towards the remainder. Without the +1 the prediction ran a page short and
	// called the mushaf finished while page 604 was still unread.
	const remaining = TOTAL_PAGES - currentPage + 1;
	if (remaining <= 0) return completedText;

	const perDay = pagesPerDay(pagesPerPrayer, enabledPrayerCount);
	const daysRemaining = Math.ceil(remaining / perDay);

	const done = new Date(today.getTime());
	done.setDate(done.getDate() + daysRemaining);

	// The card fits one line; the year earns its place only when the finish date
	// falls outside the current one.
	const showYear = done.getFullYear() > today.getFullYear();
	const months = MONTHS[language] ?? MONTHS.ru;
	const month = months[done.getMonth()];

	if (language === 'en') {
		const date = `${month} ${done.getDate()}`;
		return showYear ? `${prefix} ${date}, ${done.getFullYear()}` : `${prefix} ${date}`;
	}
	if (language === 'uz') {
		const date = `${done.getDate()}-${month}`;
		return showYear ? `${prefix} ${date} ${done.getFullYear()}` : `${prefix} ${date}`;
	}
	const date = `${done.getDate()} ${month}`;
	return showYear ? `${prefix} ${date} ${done.getFullYear()}` : `${prefix} ${date}`;
}
