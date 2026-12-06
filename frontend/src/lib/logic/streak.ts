/**
 * Which of the five streak states the row is in, and how each day in the week
 * strip should be drawn. See the Paper artboard "4 · Серия — состояния".
 *
 * Pure on purpose: the state machine is the part that can be wrong in a way a
 * screenshot will not catch.
 */

import type { StreakInfo, StreakDay } from '$lib/stores/streak';

export type MedallionTone = 'neutral' | 'gilt' | 'atRisk';

/** Which copy the row shows. The component maps these to translated strings. */
export type StreakStateKind =
	| 'atRisk'
	| 'newUser'
	| 'brokenAfterBest'
	| 'firstDay'
	| 'running';

export interface StreakState {
	kind: StreakStateKind;
	tone: MedallionTone;
	/** The number inside the medallion. */
	count: number;
	/** Best-ever streak, shown only after a reset. */
	best?: number;
	/** True once a repair has been credited today. */
	repairedToday: boolean;
}

export function streakState(streak: StreakInfo): StreakState {
	const week = streak.week ?? [];
	// A repair always pays back YESTERDAY (readingday.RecordRepair writes
	// `today - 1`), so the credited flag sits on the second-to-last day, not the
	// last one. Reading the last slot made the "counted" note unreachable.
	const repairedToday = week.length >= 2 && week[week.length - 2].repaired;

	// A repairable yesterday outranks everything else: it is the only state with
	// an action attached, and the current streak reads 0 while it is true.
	if (streak.repairable) {
		return {
			kind: 'atRisk',
			tone: 'atRisk',
			count: streak.repairable_streak || streak.current_streak,
			repairedToday
		};
	}

	if (streak.current_streak === 0) {
		return streak.longest_streak > 0
			? { kind: 'brokenAfterBest', tone: 'neutral', count: 0, best: streak.longest_streak, repairedToday }
			: { kind: 'newUser', tone: 'neutral', count: 0, repairedToday };
	}

	if (streak.current_streak === 1) {
		return { kind: 'firstDay', tone: 'gilt', count: 1, repairedToday };
	}

	return { kind: 'running', tone: 'gilt', count: streak.current_streak, repairedToday };
}

export type DotKind = 'done' | 'today' | 'missed' | 'empty';

/**
 * Today is an open ring so an unread day reads as pending rather than failed.
 * A repairable yesterday is the only dashed dot, and the only accent in the strip.
 */
export function dotKind(week: StreakDay[], index: number, repairable: boolean): DotKind {
	const day = week[index];
	if (day.pages > 0 || day.repaired) return 'done';
	if (index === week.length - 1) return 'today';
	if (index === week.length - 2 && repairable) return 'missed';
	return 'empty';
}

/**
 * The reader's daily norm: pages per prayer times the prayers they left on.
 * Floored at one, or a repair would cost nothing when no prayers are enabled.
 */
export function dailyNorm(pagesPerPrayer: number, enabledPrayerCount: number): number {
	return Math.max(1, pagesPerPrayer * (enabledPrayerCount || 1));
}

/** Paying a missed day back costs twice a normal day. */
export function repairCost(pagesPerPrayer: number, enabledPrayerCount: number): number {
	return dailyNorm(pagesPerPrayer, enabledPrayerCount) * 2;
}

/**
 * What the reader still owes today, not what the repair costs from scratch.
 *
 * The bot counts down as pages come in; the WebApp has to match or it keeps
 * demanding the full price from someone already halfway there. Today's pages are
 * the last entry of the week strip, so this needs no extra request.
 */
export function repairRemaining(week: StreakDay[], cost: number): number {
	const readToday = week.length > 0 ? week[week.length - 1].pages : 0;
	return Math.max(1, cost - readToday);
}

/**
 * Toggling a prayer chip. Returns the next selection, or null when the change
 * is refused — turning the last prayer off would silently disable the habit.
 */
export function togglePrayer(enabled: string[], id: string): string[] | null {
	if (!enabled.includes(id)) return [...enabled, id];
	if (enabled.length <= 1) return null;
	return enabled.filter((p) => p !== id);
}
