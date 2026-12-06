<script lang="ts">
	import { settings } from '$lib/stores/settings';
	import { getTranslation } from '$lib/i18n/translations';
	import { completionText, TOTAL_PAGES } from '$lib/logic/completion';

	export let currentPage: number = 111;
	export let totalPages: number = TOTAL_PAGES;
	export let pagesPerPrayer: number = 2;
	export let enabledPrayers: string[] = ['fajr', 'dhuhr', 'asr', 'maghrib', 'isha'];
	export let khatmCount: number = 0;

	$: t = (key: keyof import('$lib/i18n/translations').Translations) =>
		getTranslation($settings.language, key);

	$: progress = Math.min(100, Math.max(0, (currentPage / totalPages) * 100));
	$: enabledPrayersCount = enabledPrayers.length;

	$: finishText = completionText({
		currentPage,
		pagesPerPrayer,
		enabledPrayerCount: enabledPrayersCount,
		language: $settings.language,
		prefix: t('completionShort'),
		completedText: t('quranCompleted')
	});
</script>

<div class="hero-wrap">
	<div class="hero">
		{#if khatmCount >= 1}
			<!-- Earned, so it leads the card. Absent entirely until then. -->
			<p class="khatm">{t('khatm')} {khatmCount}</p>
		{/if}

		<div class="figures">
			<span class="page" aria-live="polite">{currentPage}</span>
			<span class="of">{t('progressText')} {totalPages}</span>
			<span class="finish">{finishText}</span>
		</div>

		<div
			class="bar"
			role="progressbar"
			aria-valuenow={currentPage}
			aria-valuemin={0}
			aria-valuemax={totalPages}
		>
			<div class="bar-fill" style="width: {progress}%"></div>
		</div>
	</div>
</div>

<style>
	.hero-wrap {
		padding: 16px 20px 0;
	}

	.hero {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 22px 20px 20px;
		border-radius: 18px;
		background: var(--color-surface);
		box-shadow: var(--lift-2);
	}

	.khatm {
		font-size: 13px;
		font-weight: 500;
		line-height: 16px;
		letter-spacing: 0.01em;
		color: var(--color-gilt);
	}

	.figures {
		display: flex;
		align-items: baseline;
		gap: 8px;
	}

	.page {
		font-size: 52px;
		font-weight: 700;
		line-height: 54px;
		letter-spacing: -0.02em;
		color: var(--color-ink);
		font-variant-numeric: tabular-nums;
	}

	.of {
		font-size: 17px;
		line-height: 22px;
		letter-spacing: -0.025em;
		color: var(--color-muted);
		/* "из 604" is one unit; breaking it after "из" reads as a typo. */
		white-space: nowrap;
		flex-shrink: 0;
	}

	.finish {
		/* Pushed to the far edge so the page number and the date read as two
		   separate facts rather than one running sentence. It is the only part
		   allowed to wrap — long month names ("11 сентября") will not fit beside
		   a 52px number on a 390px screen. */
		margin-left: auto;
		min-width: 0;
		font-size: 15px;
		line-height: 18px;
		letter-spacing: -0.01em;
		color: var(--color-muted);
		text-align: right;
		text-wrap: balance;
	}

	.bar {
		height: 4px;
		border-radius: 2px;
		background: var(--track);
		overflow: hidden;
	}

	.bar-fill {
		height: 100%;
		border-radius: 2px;
		background: var(--color-gilt);
		transition: width 0.35s ease-out;
	}
</style>
