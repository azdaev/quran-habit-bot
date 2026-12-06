import { browser } from '$app/environment';

// Simplified theme - just follows system preference
let mediaQueryListener: ((e: MediaQueryListEvent) => void) | null = null;

function applyTheme(isDark: boolean) {
    if (!browser) return;
    document.documentElement.setAttribute('data-theme', isDark ? 'dark' : 'light');
}

export function initTheme() {
    if (!browser) return;

    const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)');

    // Apply initial theme
    applyTheme(mediaQuery.matches);

    // Clean up old listener if exists (prevents memory leak)
    if (mediaQueryListener) {
        mediaQuery.removeEventListener('change', mediaQueryListener);
    }

    // Listen for system theme changes
    mediaQueryListener = (e: MediaQueryListEvent) => {
        applyTheme(e.matches);
    };
    mediaQuery.addEventListener('change', mediaQueryListener);
}
