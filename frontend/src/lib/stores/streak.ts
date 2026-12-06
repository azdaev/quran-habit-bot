import { writable } from 'svelte/store';
import { apiService } from '$lib/services/api';

/** One local day in the week strip. */
export interface StreakDay {
    date: string; // YYYY-MM-DD in the user's local timezone
    pages: number;
    repaired: boolean;
}

export interface StreakInfo {
    current_streak: number;
    longest_streak: number;
    total_pages: number;
    khatm_count: number;
    /** Seven local days ending today, oldest first. */
    week: StreakDay[];
    /** Whether yesterday can still be paid back today. */
    repairable: boolean;
    /** The run a repair would restore; only meaningful while repairable. */
    repairable_streak: number;
}

const defaultStreak: StreakInfo = {
    current_streak: 0,
    longest_streak: 0,
    total_pages: 0,
    khatm_count: 0,
    week: [],
    repairable: false,
    repairable_streak: 0
};

// Loading state
export const streakLoading = writable<boolean>(false);
export const streakError = writable<string | null>(null);

// Create streak store
function createStreakStore() {
    const { subscribe, set } = writable<StreakInfo>(defaultStreak);

    return {
        subscribe,
        set,
        load: async () => {
            try {
                streakLoading.set(true);
                streakError.set(null);

                const data = await apiService.loadStreak();
                // An older backend has no week/repair fields; the strip renders
                // empty rather than throwing on undefined.
                set({ ...defaultStreak, ...data });
            } catch (err) {
                const errorMessage = err instanceof Error ? err.message : 'Failed to load streak';
                streakError.set(errorMessage);
                console.error('❌ Streak load error:', errorMessage);

                // Fallback to default
                set(defaultStreak);
            } finally {
                streakLoading.set(false);
            }
        },
        reset: () => set(defaultStreak)
    };
}

export const streak = createStreakStore();
