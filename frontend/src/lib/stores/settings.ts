import { writable, get } from 'svelte/store';
import { apiService } from '$lib/services/api';

export type Theme = 'auto' | 'light' | 'dark';

export interface UserSettings {
    city: string;
    language: 'ru' | 'en' | 'uz';
    pages_per_prayer: number;
    is_active: boolean;
    last_page: number;
    enabled_prayers: string[];
    theme: Theme;
}

const defaultSettings: UserSettings = {
    city: 'Москва',
    language: 'ru',
    pages_per_prayer: 2,
    is_active: true,
    last_page: 111,
    enabled_prayers: ['fajr', 'dhuhr', 'asr', 'maghrib', 'isha'],
    theme: 'auto'
};

// Loading state (starts true: settings are always fetched on mount, and this
// keeps the prerendered/initial frame from flashing default values)
export const isLoading = writable<boolean>(true);
export const error = writable<string | null>(null);

// Create settings store
function createSettingsStore() {
    const { subscribe, set, update } = writable<UserSettings>(defaultSettings);

    // Serialize saves: concurrent updates queue up instead of being dropped
    let saveChain: Promise<void> = Promise.resolve();

    return {
        subscribe,
        set,
        update,
        updateField: <K extends keyof UserSettings>(field: K, value: UserSettings[K]) => {
            update(settings => ({ ...settings, [field]: value }));
        },
        reset: () => set(defaultSettings),
        load: async () => {
            try {
                isLoading.set(true);
                error.set(null);

                const data = await apiService.loadSettings();
                set(data);
            } catch (err) {
                const errorMessage = err instanceof Error ? err.message : 'Failed to load settings';
                error.set(errorMessage);

                // Fallback to default settings
                set(defaultSettings);
            } finally {
                isLoading.set(false);
            }
        },
        // Combined update and save operation; saves are serialized so rapid
        // changes are all persisted in order instead of silently dropped
        updateAndSave: async <K extends keyof UserSettings>(field: K, value: UserSettings[K]) => {
            // Capture previous value BEFORE any update
            const previousValue = get({ subscribe })[field];

            // Optimistic update
            update(settings => ({ ...settings, [field]: value }));

            // Queue the save behind any in-flight save
            const save = saveChain.then(() => apiService.updateSetting(field, value));
            saveChain = save.catch(() => {}); // keep the chain alive after failures

            try {
                await save;
            } catch (err) {
                // Revert optimistic update on error
                update(settings => ({ ...settings, [field]: previousValue }));
                throw err;
            }
        }
    };
}

export const settings = createSettingsStore();
