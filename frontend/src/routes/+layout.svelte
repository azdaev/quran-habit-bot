<script lang="ts">
    import { onMount } from 'svelte';
    import { initTheme } from '$lib/stores/theme';
    import '../app.css';

    onMount(() => {
        initTheme();

        // Initialize Telegram Web App
        if (typeof window !== 'undefined' && window.Telegram?.WebApp) {
            window.Telegram.WebApp.ready();
            window.Telegram.WebApp.expand();
        }
    });
</script>

<main>
    <slot />
</main>
