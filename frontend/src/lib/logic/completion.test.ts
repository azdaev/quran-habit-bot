import { describe, it, expect } from 'vitest';
import { completionText, pagesPerDay, TOTAL_PAGES } from './completion';

// Fixed so the assertions do not drift with the calendar.
const TODAY = new Date(2026, 6, 23); // 23 July 2026

function text(over: Partial<Parameters<typeof completionText>[0]> = {}) {
	return completionText({
		currentPage: 111,
		pagesPerPrayer: 2,
		enabledPrayerCount: 5,
		language: 'ru',
		prefix: 'закончите',
		completedText: 'Коран прочитан полностью 🎉',
		today: TODAY,
		...over
	});
}

describe('pagesPerDay', () => {
	it('multiplies pages per prayer by the enabled prayers', () => {
		expect(pagesPerDay(2, 5)).toBe(10);
		expect(pagesPerDay(1, 1)).toBe(1);
	});

	it('assumes five prayers rather than dividing by zero', () => {
		expect(pagesPerDay(2, 0)).toBe(10);
	});
});

describe('completionText', () => {
	it('formats a Russian date without the year when it lands this year', () => {
		// 493 pages left at 10/day = 50 days from 23 July -> 11 September.
		expect(text()).toBe('закончите 11 сентября');
	});

	it('formats English month-first', () => {
		expect(text({ language: 'en', prefix: 'finishing' })).toBe('finishing September 11');
	});

	it('formats Uzbek day-hyphen-month', () => {
		expect(text({ language: 'uz', prefix: 'tugatasiz' })).toBe('tugatasiz 11-sentabr');
	});

	it('adds the year once the finish date crosses into the next one', () => {
		// One page a day from page 111 lands far past new year.
		expect(text({ pagesPerPrayer: 1, enabledPrayerCount: 1 })).toMatch(/2027$/);
	});

	it('keeps the year off a date inside the current year', () => {
		expect(text()).not.toMatch(/\d{4}/);
	});

	it('still has a page to go on the last page of the mushaf', () => {
		// last_page is the next page to read. Sitting on 604 means one page left,
		// not zero — the old formula congratulated a reader who had not read it.
		expect(text({ currentPage: TOTAL_PAGES, pagesPerPrayer: 1, enabledPrayerCount: 1 })).toBe(
			'закончите 24 июля'
		);
	});

	it('congratulates only when the position is genuinely past the end', () => {
		// Reaching the end wraps last_page back to 1 and increments khatm_count, so
		// this branch is a guard against out-of-range data, not a normal state.
		expect(text({ currentPage: TOTAL_PAGES + 1 })).toBe('Коран прочитан полностью 🎉');
		expect(text({ currentPage: TOTAL_PAGES + 10 })).toBe('Коран прочитан полностью 🎉');
	});

	it('rounds a partial day up rather than promising an early finish', () => {
		// From 603: pages 603 and 604 remain — one day at 2/day.
		// From 602: three pages remain — two days, not one and a half.
		const oneDay = text({ currentPage: 603, pagesPerPrayer: 2, enabledPrayerCount: 1 });
		const twoDays = text({ currentPage: 602, pagesPerPrayer: 2, enabledPrayerCount: 1 });
		expect(oneDay).toBe('закончите 24 июля');
		expect(twoDays).toBe('закончите 25 июля');
	});

	it('falls back to Russian months for an unknown language', () => {
		expect(text({ language: 'de' as 'ru' })).toBe('закончите 11 сентября');
	});
});
