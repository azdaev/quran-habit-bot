import { browser, dev } from '$app/environment';
import type { UserSettings } from '$lib/stores/settings';
import type { StreakInfo } from '$lib/stores/streak';

// Environment detection
export const isLocal = dev || (browser && (
    window.location.hostname === 'localhost' || 
    window.location.hostname === '127.0.0.1' ||
    window.location.hostname === '0.0.0.0'
));

// API Configuration
const API_BASE_URL = isLocal ? '' : (import.meta.env.VITE_API_URL || '');

// Mock data for local development
const defaultMockSettings: UserSettings = {
    city: 'Москва',
    language: 'ru',
    pages_per_prayer: 2,
    is_active: true,
    last_page: 111,
    enabled_prayers: ['fajr', 'dhuhr', 'asr', 'maghrib', 'isha'],
    theme: 'auto'
};

// Local-dev mock. The week is generated relative to today so the strip always
// ends on the real current weekday instead of a frozen one.
function mockWeek(): StreakInfo['week'] {
    const days: StreakInfo['week'] = [];
    for (let i = 6; i >= 0; i--) {
        const d = new Date();
        d.setDate(d.getDate() - i);
        days.push({
            date: d.toISOString().slice(0, 10),
            pages: i === 0 ? 0 : 2,
            repaired: false
        });
    }
    return days;
}

const defaultMockStreak: StreakInfo = {
    current_streak: 12,
    longest_streak: 34,
    total_pages: 1247,
    khatm_count: 2,
    week: mockWeek(),
    repairable: false,
    repairable_streak: 0
};

// LocalStorage key for mock settings
const MOCK_SETTINGS_KEY = 'quran_habit_mock_settings';

// Get mock settings from localStorage or use default
function getMockSettings(): UserSettings {
    if (browser) {
        const stored = localStorage.getItem(MOCK_SETTINGS_KEY);
        if (stored) {
            try {
                return JSON.parse(stored);
            } catch (e) {
                console.error('Failed to parse stored settings:', e);
            }
        }
    }
    return { ...defaultMockSettings };
}

// Save mock settings to localStorage
function saveMockSettings(settings: UserSettings): void {
    if (browser) {
        localStorage.setItem(MOCK_SETTINGS_KEY, JSON.stringify(settings));
    }
}

// API Service
class ApiService {
    private getAuthHeaders(): HeadersInit {
        const headers: HeadersInit = {
            'Content-Type': 'application/json'
        };

        if (browser && window.Telegram?.WebApp?.initData) {
            headers.Authorization = `tma ${window.Telegram.WebApp.initData}`;
        }

        return headers;
    }

    async loadSettings(): Promise<UserSettings> {
        if (isLocal) {
            // Simulate network delay for local development
            await new Promise(resolve => setTimeout(resolve, 500));
            const settings = getMockSettings();
            console.log('📥 Loaded settings from localStorage:', settings);
            return settings;
        }

        try {
            const response = await fetch(`${API_BASE_URL}/api/v1/user/settings`, {
                headers: this.getAuthHeaders()
            });

            if (!response.ok) {
                throw new Error(`HTTP error! status: ${response.status}`);
            }

            const data = await response.json();
            return data;
        } catch (error) {
            console.error('❌ Failed to load settings from API:', error);
            throw new Error('Failed to load settings');
        }
    }

    async loadStreak(): Promise<StreakInfo> {
        if (isLocal) {
            // Simulate network delay for local development
            await new Promise(resolve => setTimeout(resolve, 200));
            console.log('📥 Loaded mock streak data:', defaultMockStreak);
            return defaultMockStreak;
        }

        try {
            const response = await fetch(`${API_BASE_URL}/api/v1/user/streak`, {
                headers: this.getAuthHeaders()
            });

            if (!response.ok) {
                throw new Error(`HTTP error! status: ${response.status}`);
            }

            const data = await response.json();
            return data;
        } catch (error) {
            console.error('❌ Failed to load streak from API:', error);
            throw new Error('Failed to load streak');
        }
    }

    async updateSetting<K extends keyof UserSettings>(
        field: K,
        value: UserSettings[K]
    ): Promise<void> {
        if (isLocal) {
            // Simulate network delay
            await new Promise(resolve => setTimeout(resolve, 200));

            // Update mock settings in localStorage
            const currentSettings = getMockSettings();
            const updatedSettings = { ...currentSettings, [field]: value };
            saveMockSettings(updatedSettings);
            console.log(`✅ Saved ${field} to localStorage:`, value);
            return;
        }

        try {
            const endpoint = this.getEndpointForField(field);
            const response = await fetch(`${API_BASE_URL}/api/v1/user/${endpoint}`, {
                method: 'PUT',
                headers: this.getAuthHeaders(),
                body: JSON.stringify({ [field]: value })
            });

            if (!response.ok) {
                throw new Error(`HTTP error! status: ${response.status}`);
            }
        } catch (error) {
            console.error(`❌ Failed to update ${field}:`, error);
            throw new Error(`Failed to update ${field}`);
        }
    }

    private getEndpointForField<K extends keyof UserSettings>(field: K): string {
        const endpointMap: Record<keyof UserSettings, string> = {
            city: 'city',
            language: 'language',
            pages_per_prayer: 'pages-per-prayer',
            is_active: 'active',
            last_page: 'last-page',
            enabled_prayers: 'enabled-prayers',
            theme: 'theme'
        };

        return endpointMap[field];
    }

    // Utility method to check if we're in production
    isProduction(): boolean {
        return !isLocal;
    }

    // Get current environment info
    getEnvironmentInfo() {
        return {
            isLocal,
            isDev: dev,
            hostname: browser ? window.location.hostname : 'server',
            apiBaseUrl: API_BASE_URL
        };
    }
}

// Export singleton instance
export const apiService = new ApiService();

// Export for debugging
if (browser && dev) {
    (window as any).apiService = apiService;
}
