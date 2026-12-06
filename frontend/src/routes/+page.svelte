<script lang="ts">
    import { onMount } from 'svelte';
    import HeroCard from '$lib/components/HeroCard.svelte';
    import StreakRow from '$lib/components/StreakRow.svelte';
    import SettingsForm from '$lib/components/SettingsForm.svelte';
    import { settings, error as loadError, isLoading } from '$lib/stores/settings';
    import { streak } from '$lib/stores/streak';
    import { getTranslation } from '$lib/i18n/translations';
    import { dailyNorm, repairCost } from '$lib/logic/streak';

    // Reactive page title based on language
    $: pageTitle = getTranslation($settings.language, 'settings') + ' - Quran Habit Bot';
    $: pageDescription = $settings.language === 'en'
        ? 'Settings for Quran reading'
        : 'Настройки для чтения Корана';

    function loadAll() {
        settings.load();
        streak.load();
    }

    // Mirrors reading.DailyNorm in the bot, floor included — see $lib/logic/streak.
    $: norm = dailyNorm($settings.pages_per_prayer, $settings.enabled_prayers.length);
    $: repairPages = repairCost($settings.pages_per_prayer, $settings.enabled_prayers.length);

    onMount(() => {
        // Set page title
        if (typeof document !== 'undefined') {
            document.title = pageTitle;
        }
        loadAll();
    });
    
    // Update title when language changes
    $: if (typeof document !== 'undefined' && pageTitle) {
        document.title = pageTitle;
    }
</script>

<svelte:head>
    <title>{pageTitle}</title>
    <meta name="description" content={pageDescription} />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
</svelte:head>

<div class="app">
    {#if $loadError}
        <!-- Load failed: show an honest error state instead of editable default values -->
        <div class="load-error" role="alert">
            <div class="load-error-icon">📡</div>
            <p class="load-error-text">{getTranslation($settings.language, 'loadFailed')}</p>
            <button type="button" class="load-error-retry" on:click={loadAll}>
                {getTranslation($settings.language, 'retry')}
            </button>
        </div>
    {:else if $isLoading}
        <!-- Loading: spinner instead of a form pre-filled with default values -->
        <div class="loading-state" aria-busy="true" aria-label={getTranslation($settings.language, 'loading')}>
            <div class="loading-spinner"></div>
        </div>
    {:else}
        <HeroCard
            currentPage={$settings.last_page}
            pagesPerPrayer={$settings.pages_per_prayer}
            enabledPrayers={$settings.enabled_prayers}
            khatmCount={$streak.khatm_count}
        />

        <StreakRow streak={$streak} dailyNorm={norm} {repairPages} />

        <SettingsForm />
    {/if}
</div>

<style>
    .app {
        min-height: 100vh;
        background: var(--bg-primary);
    }

    .load-error {
        min-height: 80vh;
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        gap: 16px;
        padding: 0 32px;
        text-align: center;
    }

    .load-error-icon {
        font-size: 48px;
        line-height: 1;
    }

    .load-error-text {
        margin: 0;
        font-size: 17px;
        line-height: 1.4;
        color: var(--text-primary);
    }

    .load-error-retry {
        min-height: 48px;
        padding: 12px 32px;
        border: none;
        border-radius: 10px;
        background: var(--tg-theme-button-color, #007aff);
        color: var(--tg-theme-button-text-color, #fff);
        font-size: 17px;
        font-weight: 600;
        font-family: inherit;
        cursor: pointer;
        -webkit-tap-highlight-color: transparent;
    }

    .load-error-retry:active {
        opacity: 0.8;
    }

    .loading-state {
        min-height: 80vh;
        display: flex;
        align-items: center;
        justify-content: center;
    }

    .loading-spinner {
        width: 32px;
        height: 32px;
        border: 3px solid var(--border-primary);
        border-radius: 50%;
        border-top-color: var(--accent-primary);
        animation: spin 1s ease-in-out infinite;
    }

    @keyframes spin {
        to {
            transform: rotate(360deg);
        }
    }
</style>