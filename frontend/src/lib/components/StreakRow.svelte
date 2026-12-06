<script lang="ts">
	import { settings } from '$lib/stores/settings';
	import { getTranslation, pagesWord, daysWordGenitive } from '$lib/i18n/translations';
	import { streakState, dotKind, repairRemaining } from '$lib/logic/streak';
	import type { StreakInfo } from '$lib/stores/streak';

	export let streak: StreakInfo;
	/** The user's daily norm: pages_per_prayer × enabled prayers, floored at 1. */
	export let dailyNorm: number = 1;
	/** Pages owed today to pay yesterday back — twice the daily norm. */
	export let repairPages: number = 2;

	// Show what is still owed, not the sticker price: the bot counts down as
	// pages come in, and the two must not disagree on the same debt.
	$: owed = repairRemaining(streak.week ?? [], repairPages);

	$: t = (key: keyof import('$lib/i18n/translations').Translations) =>
		getTranslation($settings.language, key);
	$: lang = $settings.language;

	$: week = streak.week ?? [];
	// The state machine lives in $lib/logic/streak so it can be tested without a
	// DOM; this component only maps its verdict onto copy.
	$: base = streakState(streak);
	$: repairedToday = base.repairedToday;

	$: state = {
		...base,
		title: {
			atRisk: t('streakFrozen'),
			newUser: t('startStreakToday'),
			brokenAfterBest: t('startOver'),
			firstDay: t('firstDayOfStreak'),
			running: base.repairedToday ? t('streakAlive') : daysWord(base.count)
		}[base.kind],
		meta: base.best !== undefined ? `${t('best')} ${base.best}` : undefined,
		hint: base.kind === 'newUser' ? t('startStreakHint') : undefined
	};

	/** Russian needs день/дня/дней; the other two languages have one form. */
	function daysWord(n: number): string {
		if (lang === 'uz') return 'kun ketma-ket';
		if (lang === 'en') return n === 1 ? 'day streak' : 'days streak';
		const lastTwo = n % 100;
		const lastOne = n % 10;
		let word = 'дней';
		if (lastTwo < 11 || lastTwo > 14) {
			if (lastOne === 1) word = 'день';
			else if (lastOne >= 2 && lastOne <= 4) word = 'дня';
		}
		return `${word} подряд`;
	}

	function weekdayLabel(iso: string): string {
		const d = new Date(`${iso}T00:00:00`);
		try {
			return d.toLocaleDateString(lang === 'uz' ? 'uz' : lang, { weekday: 'short' }).toLowerCase();
		} catch {
			return d.toLocaleDateString('ru', { weekday: 'short' }).toLowerCase();
		}
	}

	// The design's copy was written against a one-page norm ("2 страницы вместо
	// одной"). A real user on five prayers owes 20, which needs a different
	// plural and a real "instead of" number — so every count is substituted.
	function fill(key: 'repairBody' | 'repairCta', days: number): string {
		return t(key)
			.replace('{pages}', String(owed))
			.replace('{pagesWord}', pagesWord(owed, lang))
			.replace('{norm}', String(dailyNorm))
			.replace('{days}', String(days))
			.replace('{daysWord}', daysWordGenitive(days, lang));
	}

	function openBot() {
		// The WebApp cannot record a reading — confirmations live in the chat.
		// Closing lands the user exactly where the pages are.
		window.Telegram?.WebApp?.close?.();
	}
</script>

<section class="streak" aria-label={t('streak')}>
	<div class="row">
		<div class="medallion" class:gilt={state.tone === 'gilt'} class:at-risk={state.tone === 'atRisk'}>
			<svg width="56" height="56" viewBox="0 0 64 64" aria-hidden="true">
				<rect
					x="12"
					y="12"
					width="40"
					height="40"
					rx="8"
					transform="rotate(45 32 32)"
					fill="none"
					stroke="var(--medallion-stroke)"
					stroke-width="1.7"
					stroke-dasharray={state.tone === 'atRisk' ? '4 4' : undefined}
				/>
				<rect
					x="16"
					y="16"
					width="32"
					height="32"
					rx="6"
					fill="var(--color-bg)"
					stroke="var(--color-border)"
					stroke-width="1.2"
				/>
			</svg>
			<span class="medallion-count">{state.count}</span>
		</div>

		<div class="info">
			<p class="title">
				{state.title}
				{#if state.meta}<span class="meta">{state.meta}</span>{/if}
			</p>

			{#if state.hint}
				<p class="hint">{state.hint}</p>
			{:else if week.length > 0}
				<ol class="week">
					{#each week as day, i (day.date)}
						<li class="day">
							<span class="dot {dotKind(week, i, streak.repairable)}"></span>
							<span class="weekday" class:current={i === week.length - 1}>
								{weekdayLabel(day.date)}
							</span>
						</li>
					{/each}
				</ol>
			{/if}
		</div>
	</div>

	{#if streak.repairable}
		<!-- The one loud surface in the app, and only when a streak is actually
		     on the line. Nothing here is for sale: the day is repaid by reading. -->
		<div class="repair">
			<h2 class="repair-title">{t('repairTitle')}</h2>
			<p class="repair-body">{fill('repairBody', state.count)}</p>
			<button type="button" class="repair-cta" on:click={openBot}>
				<span>{fill('repairCta', state.count)}</span>
				<svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true">
					<path
						d="M2 7h10M8 3l4 4-4 4"
						fill="none"
						stroke="currentColor"
						stroke-width="1.8"
						stroke-linecap="round"
						stroke-linejoin="round"
					/>
				</svg>
			</button>
			<p class="repair-cooldown">{t('repairCooldown')}</p>
		</div>
	{:else if repairedToday}
		<p class="saved">
			<svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true">
				<circle cx="12" cy="12" r="9" fill="none" stroke="var(--color-gilt)" stroke-width="1.8" />
				<path
					d="M8 12.5l2.7 2.7L16 9.5"
					fill="none"
					stroke="var(--color-gilt)"
					stroke-width="1.8"
					stroke-linecap="round"
					stroke-linejoin="round"
				/>
			</svg>
			<span>{t('repairCredited')}</span>
		</p>
	{/if}
</section>

<style>
	.streak {
		display: flex;
		flex-direction: column;
		gap: 14px;
		padding: 24px 24px 0;
	}

	.row {
		display: flex;
		align-items: center;
		gap: 14px;
	}

	.medallion {
		--medallion-stroke: var(--color-border);
		position: relative;
		width: 56px;
		height: 56px;
		flex-shrink: 0;
	}

	.medallion.gilt {
		--medallion-stroke: var(--color-gilt);
	}

	.medallion.at-risk {
		--medallion-stroke: var(--color-accent);
	}

	.medallion-count {
		position: absolute;
		inset: 0;
		display: flex;
		align-items: center;
		justify-content: center;
		font-size: 20px;
		font-weight: 700;
		line-height: 22px;
		color: var(--color-faint);
		font-variant-numeric: tabular-nums;
	}

	.medallion.gilt .medallion-count {
		color: var(--color-ink);
	}

	.medallion.at-risk .medallion-count {
		color: var(--color-accent);
	}

	.info {
		display: flex;
		flex-direction: column;
		gap: 7px;
		min-width: 0;
	}

	.title {
		font-size: 17px;
		font-weight: 600;
		line-height: 22px;
		letter-spacing: -0.025em;
		color: var(--color-ink);
	}

	.meta {
		margin-left: 6px;
		font-size: 13px;
		font-weight: 400;
		line-height: 16px;
		letter-spacing: -0.01em;
		color: var(--color-muted);
	}

	.hint {
		font-size: 15px;
		line-height: 20px;
		letter-spacing: -0.01em;
		color: var(--color-muted);
	}

	.week {
		display: flex;
		gap: 9px;
		list-style: none;
	}

	.day {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 3px;
	}

	.dot {
		width: 10px;
		height: 10px;
		border-radius: 50%;
		flex-shrink: 0;
	}

	.dot.done {
		background: var(--color-gilt);
	}

	.dot.empty {
		border: 1px solid var(--color-border);
	}

	.dot.today {
		border: 1.5px solid var(--color-gilt);
	}

	.dot.missed {
		border: 1.5px dashed var(--color-accent);
	}

	.weekday {
		font-size: 10px;
		line-height: 12px;
		color: var(--color-muted);
	}

	.weekday.current {
		font-weight: 600;
		color: var(--color-ink);
	}

	.repair {
		display: flex;
		flex-direction: column;
		gap: 12px;
		padding: 18px 18px 14px;
		border-radius: 16px;
		background: var(--color-accent);
		box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.15), 0 6px 16px rgba(125, 42, 53, 0.3);
	}

	.repair-title {
		font-size: 19px;
		font-weight: 700;
		line-height: 24px;
		letter-spacing: -0.01em;
		color: var(--color-surface);
	}

	.repair-body {
		font-size: 15px;
		line-height: 21px;
		letter-spacing: -0.01em;
		color: rgba(251, 248, 239, 0.85);
	}

	.repair-cta {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 8px;
		min-height: 50px;
		border: none;
		border-radius: 12px;
		background: var(--color-surface);
		color: var(--color-accent);
		font-family: inherit;
		font-size: 17px;
		font-weight: 600;
		letter-spacing: -0.01em;
		cursor: pointer;
		box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.9), 0 3px 6px rgba(40, 10, 15, 0.35);
		-webkit-tap-highlight-color: transparent;
	}

	.repair-cta:active {
		transform: scale(0.99);
	}

	.repair-cooldown {
		font-size: 13px;
		line-height: 16px;
		letter-spacing: -0.01em;
		text-align: center;
		color: rgba(251, 248, 239, 0.6);
	}

	.saved {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 12px 14px;
		border-radius: 12px;
		background: color-mix(in srgb, var(--color-gilt) 12%, transparent);
		font-size: 13px;
		font-weight: 500;
		line-height: 18px;
		letter-spacing: -0.01em;
		color: var(--color-ink);
	}

	.saved svg {
		flex-shrink: 0;
	}
</style>
