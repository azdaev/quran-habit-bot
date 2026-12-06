import { describe, it, expect } from 'vitest';
import { pagesWord, daysWordGenitive, getTranslation } from './translations';

// The repair copy is built from these at render time. It shipped wrong once —
// the Paper mockup was written against a one-page norm, so a reader on five
// prayers saw "Прочитай сегодня 20 страницы вместо одной".
describe('pagesWord (ru)', () => {
	it('uses the accusative singular after 1', () => {
		expect(pagesWord(1, 'ru')).toBe('страницу');
		expect(pagesWord(21, 'ru')).toBe('страницу');
		expect(pagesWord(101, 'ru')).toBe('страницу');
	});

	it('uses the paucal form after 2 through 4', () => {
		for (const n of [2, 3, 4, 22, 34, 104]) {
			expect(pagesWord(n, 'ru')).toBe('страницы');
		}
	});

	it('uses the genitive plural after 5 through 9 and 0', () => {
		for (const n of [0, 5, 9, 10, 20, 25, 100]) {
			expect(pagesWord(n, 'ru')).toBe('страниц');
		}
	});

	it('uses the genitive plural through the 11-14 exception', () => {
		// The trap: 11-14 take "страниц" even though they end in 1-4.
		for (const n of [11, 12, 13, 14, 111, 112, 113, 114]) {
			expect(pagesWord(n, 'ru')).toBe('страниц');
		}
	});

	it('covers the real repair amounts a reader can hit', () => {
		// pages_per_prayer 1..30 across 1..5 prayers, doubled.
		for (let perPrayer = 1; perPrayer <= 30; perPrayer++) {
			for (let prayers = 1; prayers <= 5; prayers++) {
				const n = perPrayer * prayers * 2;
				expect(['страницу', 'страницы', 'страниц']).toContain(pagesWord(n, 'ru'));
			}
		}
		expect(pagesWord(20, 'ru')).toBe('страниц');
		expect(pagesWord(2, 'ru')).toBe('страницы');
	});
});

describe('pagesWord (en, uz)', () => {
	it('pluralises English on anything but one', () => {
		expect(pagesWord(1, 'en')).toBe('page');
		expect(pagesWord(0, 'en')).toBe('pages');
		expect(pagesWord(2, 'en')).toBe('pages');
		expect(pagesWord(21, 'en')).toBe('pages');
	});

	it('leaves Uzbek uninflected', () => {
		for (const n of [0, 1, 2, 5, 11, 21]) {
			expect(pagesWord(n, 'uz')).toBe('sahifa');
		}
	});
});

describe('daysWordGenitive', () => {
	it('uses "дня" only after a bare 1', () => {
		expect(daysWordGenitive(21, 'ru')).toBe('дня');
		expect(daysWordGenitive(11, 'ru')).toBe('дней');
		expect(daysWordGenitive(3, 'ru')).toBe('дней');
		expect(daysWordGenitive(7, 'ru')).toBe('дней');
	});

	it('handles English and Uzbek', () => {
		expect(daysWordGenitive(1, 'en')).toBe('day');
		expect(daysWordGenitive(12, 'en')).toBe('days');
		expect(daysWordGenitive(12, 'uz')).toBe('kunlik');
	});
});

describe('repair copy templates', () => {
	it('leaves no placeholder unfilled in any language', () => {
		const fill = (s: string) =>
			s
				.replace('{pages}', '20')
				.replace('{pagesWord}', 'страниц')
				.replace('{norm}', '10')
				.replace('{days}', '12')
				.replace('{daysWord}', 'дней');

		for (const lang of ['ru', 'en', 'uz'] as const) {
			for (const key of ['repairBody', 'repairCta'] as const) {
				expect(fill(getTranslation(lang, key))).not.toMatch(/\{[a-zA-Z]+\}/);
			}
		}
	});

	it('reads correctly for the default one-page reader', () => {
		const body = getTranslation('ru', 'repairBody')
			.replace('{pages}', '2')
			.replace('{pagesWord}', pagesWord(2, 'ru'))
			.replace('{norm}', '1')
			.replace('{days}', '12')
			.replace('{daysWord}', daysWordGenitive(12, 'ru'));
		expect(body).toBe('Прочитай сегодня 2 страницы вместо 1, и серия из 12 дней продолжится.');
	});

	it('reads correctly for a five-prayer reader — the case that was broken', () => {
		const cta = getTranslation('ru', 'repairCta')
			.replace('{pages}', '20')
			.replace('{pagesWord}', pagesWord(20, 'ru'));
		expect(cta).toBe('Читать 20 страниц');
	});
});

describe('getTranslation', () => {
	it('falls back to Russian for a key missing in another language', () => {
		expect(getTranslation('en', 'khatm')).toBe('Khatm');
		expect(getTranslation('uz', 'khatm')).toBe('Xatm');
	});
});
