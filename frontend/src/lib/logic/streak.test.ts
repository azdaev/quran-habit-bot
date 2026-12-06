import { describe, it, expect } from 'vitest';
import { streakState, dotKind, dailyNorm, repairCost, repairRemaining, togglePrayer } from './streak';
import type { StreakInfo, StreakDay } from '$lib/stores/streak';

function week(pages: number[], repaired: boolean[] = []): StreakDay[] {
	return pages.map((p, i) => ({
		date: `2026-07-${String(17 + i).padStart(2, '0')}`,
		pages: p,
		repaired: repaired[i] ?? false
	}));
}

function streak(over: Partial<StreakInfo> = {}): StreakInfo {
	return {
		current_streak: 0,
		longest_streak: 0,
		total_pages: 0,
		khatm_count: 0,
		week: week([0, 0, 0, 0, 0, 0, 0]),
		repairable: false,
		repairable_streak: 0,
		...over
	};
}

describe('streakState', () => {
	it('shows the empty prompt to someone who has never read', () => {
		const s = streakState(streak());
		expect(s.kind).toBe('newUser');
		expect(s.tone).toBe('neutral');
		expect(s.count).toBe(0);
		expect(s.best).toBeUndefined();
	});

	it('offers the personal best to someone starting over', () => {
		const s = streakState(streak({ current_streak: 0, longest_streak: 34 }));
		expect(s.kind).toBe('brokenAfterBest');
		expect(s.best).toBe(34);
		expect(s.tone).toBe('neutral');
	});

	it('separates the first day from a running streak', () => {
		expect(streakState(streak({ current_streak: 1 })).kind).toBe('firstDay');
		expect(streakState(streak({ current_streak: 2 })).kind).toBe('running');
	});

	it('gilds a running streak and carries its length', () => {
		const s = streakState(streak({ current_streak: 12 }));
		expect(s).toMatchObject({ kind: 'running', tone: 'gilt', count: 12 });
	});

	it('lets a repairable yesterday outrank the current streak of zero', () => {
		// This is the bug worth guarding: current_streak is 0 the moment yesterday
		// is missed, so ordering these checks the other way would show "0 days"
		// next to an offer promising to restore 12.
		const s = streakState(
			streak({ current_streak: 0, longest_streak: 20, repairable: true, repairable_streak: 12 })
		);
		expect(s.kind).toBe('atRisk');
		expect(s.tone).toBe('atRisk');
		expect(s.count).toBe(12);
	});

	it('falls back to the current streak when the at-risk length is missing', () => {
		const s = streakState(streak({ current_streak: 5, repairable: true, repairable_streak: 0 }));
		expect(s.count).toBe(5);
	});

	it('reports a repair credited today by looking at yesterday', () => {
		// RecordRepair writes `today - 1`, so the flag lands on the second-to-last
		// slot. Checking the last slot instead made the state unreachable in
		// production while still passing a test that fabricated it on today.
		const repaidYesterday = week(
			[1, 1, 1, 1, 1, 0, 1],
			[false, false, false, false, false, true, false]
		);
		expect(streakState(streak({ current_streak: 7, week: repaidYesterday })).repairedToday).toBe(true);

		const noRepair = week([1, 1, 1, 1, 1, 1, 1]);
		expect(streakState(streak({ current_streak: 7, week: noRepair })).repairedToday).toBe(false);

		// An old repair further back in the week is not "credited today".
		const repaidEarlier = week(
			[1, 0, 1, 1, 1, 1, 1],
			[false, true, false, false, false, false, false]
		);
		expect(streakState(streak({ current_streak: 7, week: repaidEarlier })).repairedToday).toBe(false);
	});

	it('survives a response with no week at all', () => {
		// An older backend returns no week; the row must still pick a state.
		const s = streakState({ ...streak(), week: undefined as unknown as StreakDay[] });
		expect(s.kind).toBe('newUser');
		expect(s.repairedToday).toBe(false);
	});
});

describe('dotKind', () => {
	const w = week([2, 0, 0, 2, 0, 0, 0], [false, true, false, false, false, false, false]);

	it('fills a day that has pages', () => {
		expect(dotKind(w, 0, false)).toBe('done');
	});

	it('fills a repaired day even though it has no pages', () => {
		expect(dotKind(w, 1, false)).toBe('done');
	});

	it('leaves an ordinary missed day empty', () => {
		expect(dotKind(w, 2, false)).toBe('empty');
	});

	it('draws today as an open ring when it has not been read yet', () => {
		expect(dotKind(w, 6, false)).toBe('today');
	});

	it('marks yesterday as missed only while a repair is on offer', () => {
		expect(dotKind(w, 5, true)).toBe('missed');
		expect(dotKind(w, 5, false)).toBe('empty');
	});

	it('keeps today an open ring even when a repair is on offer', () => {
		expect(dotKind(w, 6, true)).toBe('today');
	});
});

describe('dailyNorm and repairCost', () => {
	it('multiplies pages per prayer by the enabled prayers', () => {
		expect(dailyNorm(2, 5)).toBe(10);
		expect(repairCost(2, 5)).toBe(20);
	});

	it('never lets the norm fall to zero with no prayers enabled', () => {
		// A zero norm would make "read twice your norm" free.
		expect(dailyNorm(3, 0)).toBe(3);
		expect(repairCost(3, 0)).toBe(6);
		expect(dailyNorm(0, 0)).toBe(1);
	});

	it('handles the default one-page-after-Maghrib setup', () => {
		expect(dailyNorm(1, 1)).toBe(1);
		expect(repairCost(1, 1)).toBe(2);
	});
});

describe('repairRemaining', () => {
	it('counts down as today\'s pages come in', () => {
		expect(repairRemaining(week([0, 0, 0, 0, 0, 0, 0]), 20)).toBe(20);
		expect(repairRemaining(week([0, 0, 0, 0, 0, 0, 8]), 20)).toBe(12);
	});

	it('never drops to zero or below while the offer is still up', () => {
		// A zero would render "Читать 0 страниц"; the offer disappears on its own
		// once the repair is credited.
		expect(repairRemaining(week([0, 0, 0, 0, 0, 0, 20]), 20)).toBe(1);
		expect(repairRemaining(week([0, 0, 0, 0, 0, 0, 50]), 20)).toBe(1);
	});

	it('falls back to the full cost with no week data', () => {
		expect(repairRemaining([], 20)).toBe(20);
	});
});

describe('togglePrayer', () => {
	it('adds a prayer that was off', () => {
		expect(togglePrayer(['maghrib'], 'fajr')).toEqual(['maghrib', 'fajr']);
	});

	it('removes a prayer when others remain', () => {
		expect(togglePrayer(['fajr', 'maghrib'], 'fajr')).toEqual(['maghrib']);
	});

	it('refuses to turn off the last prayer', () => {
		// Zero prayers means no reminders at all, with the reminders switch still
		// reading "on" — the setting would lie.
		expect(togglePrayer(['maghrib'], 'maghrib')).toBeNull();
	});
});
