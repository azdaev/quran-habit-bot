<script lang="ts">
	import { settings, isLoading, type UserSettings, type Theme } from '$lib/stores/settings';
	import { getTranslation, type Translations } from '$lib/i18n/translations';
	import { togglePrayer } from '$lib/logic/streak';
	import RowIcon from './RowIcon.svelte';

	const TOTAL_PAGES = 604;

	let cityInputValue = '';
	let pageInputValue = '';
	let saveError: string | null = null;
	/** Only one row opens at a time — two open editors would push the screen apart. */
	let openRow: 'city' | 'language' | 'page' | null = null;

	function showError(message: string) {
		saveError = message;
		setTimeout(() => (saveError = null), 3000);
	}

	async function updateSetting<K extends keyof UserSettings>(field: K, value: UserSettings[K]) {
		try {
			await settings.updateAndSave(field, value);
		} catch {
			showError(getTranslation($settings.language, 'error'));
		}
	}

	function toggleRow(row: 'city' | 'language' | 'page') {
		openRow = openRow === row ? null : row;
	}

	function commitCity() {
		const trimmed = cityInputValue.trim();
		if (trimmed && trimmed !== $settings.city) {
			updateSetting('city', trimmed);
		} else {
			cityInputValue = $settings.city || '';
		}
		openRow = null;
	}

	function commitPage() {
		const parsed = parseInt(pageInputValue, 10);
		if (!Number.isNaN(parsed)) {
			const clamped = Math.min(TOTAL_PAGES, Math.max(1, parsed));
			if (clamped !== $settings.last_page) {
				updateSetting('last_page', clamped);
			}
		}
		pageInputValue = String($settings.last_page);
		openRow = null;
	}

	function onEnter(event: KeyboardEvent) {
		if (event.key === 'Enter') (event.target as HTMLInputElement).blur();
	}

	function stepPages(delta: number) {
		const next = $settings.pages_per_prayer + delta;
		if (next >= 1 && next <= 30) updateSetting('pages_per_prayer', next);
	}

	function stepPage(delta: number) {
		const next = $settings.last_page + delta;
		if (next >= 1 && next <= TOTAL_PAGES) updateSetting('last_page', next);
	}

	function handlePrayerTap(id: string) {
		// Returns null when the change is refused — never leave zero prayers on.
		const next = togglePrayer($settings.enabled_prayers, id);
		if (next) updateSetting('enabled_prayers', next);
	}

	const prayers: { id: string; key: keyof Translations }[] = [
		{ id: 'fajr', key: 'fajr' },
		{ id: 'dhuhr', key: 'dhuhr' },
		{ id: 'asr', key: 'asr' },
		{ id: 'maghrib', key: 'maghrib' },
		{ id: 'isha', key: 'isha' }
	];

	const languages: { id: 'ru' | 'en' | 'uz'; key: keyof Translations }[] = [
		{ id: 'ru', key: 'russian' },
		{ id: 'en', key: 'english' },
		{ id: 'uz', key: 'uzbek' }
	];

	const themes: { id: Theme; key: keyof Translations }[] = [
		{ id: 'auto', key: 'themeAuto' },
		{ id: 'light', key: 'themeLight' },
		{ id: 'dark', key: 'themeDark' }
	];

	$: t = (key: keyof Translations) => getTranslation($settings.language, key);
	$: languageName = t(languages.find((l) => l.id === $settings.language)?.key ?? 'russian');
	$: if ($settings.city !== undefined) cityInputValue = $settings.city || '';
	$: if ($settings.last_page !== undefined) pageInputValue = String($settings.last_page);
</script>

{#if saveError}
	<div class="toast-error" role="alert">{saveError}</div>
{/if}

<div class="settings">
	<!-- Where and in what language -->
	<div class="group">
		<div class="row-block">
			<button type="button" class="row" on:click={() => toggleRow('city')} disabled={$isLoading}>
				<span class="row-left">
					<RowIcon name="pin" />
					<span class="row-label">{t('city')}</span>
				</span>
				<span class="row-right">
					<span class="row-value">{$settings.city || t('selectCity')}</span>
					<span class="chevron" class:open={openRow === 'city'}></span>
				</span>
			</button>
			{#if openRow === 'city'}
				<div class="editor">
					<!-- svelte-ignore a11y-autofocus -->
					<input
						class="text-input"
						type="text"
						autofocus
						placeholder={t('enterYourCity')}
						bind:value={cityInputValue}
						on:blur={commitCity}
						on:keydown={onEnter}
						aria-label={t('city')}
					/>
				</div>
			{/if}
		</div>

		<div class="row-block">
			<button type="button" class="row" on:click={() => toggleRow('language')} disabled={$isLoading}>
				<span class="row-left">
					<RowIcon name="globe" />
					<span class="row-label">{t('language')}</span>
				</span>
				<span class="row-right">
					<span class="row-value">{languageName}</span>
					<span class="chevron" class:open={openRow === 'language'}></span>
				</span>
			</button>
			{#if openRow === 'language'}
				<div class="editor">
					<div class="segment wide" role="radiogroup" aria-label={t('language')}>
						{#each languages as language}
							<button
								type="button"
								class="segment-option"
								class:selected={$settings.language === language.id}
								role="radio"
								aria-checked={$settings.language === language.id}
								disabled={$isLoading}
								on:click={() => {
									updateSetting('language', language.id);
									openRow = null;
								}}
							>
								{t(language.key)}
							</button>
						{/each}
					</div>
				</div>
			{/if}
		</div>
	</div>

	<!-- How much, and where they are now -->
	<div class="group">
		<div class="row tall">
			<span class="row-left">
				<RowIcon name="book" />
				<span class="row-label">{t('pagesPerPrayer')}</span>
			</span>
			<span class="row-right">
				<div class="stepper">
					<button
						type="button"
						class="step"
						on:click={() => stepPages(-1)}
						disabled={$isLoading || $settings.pages_per_prayer <= 1}
						aria-label="{t('pagesPerPrayer')} −1"
					>−</button>
					<span class="step-value" aria-live="polite">{$settings.pages_per_prayer}</span>
					<button
						type="button"
						class="step"
						on:click={() => stepPages(1)}
						disabled={$isLoading || $settings.pages_per_prayer >= 30}
						aria-label="{t('pagesPerPrayer')} +1"
					>+</button>
				</div>
			</span>
		</div>

		<div class="row-block">
			<button type="button" class="row" on:click={() => toggleRow('page')} disabled={$isLoading}>
				<span class="row-left">
					<RowIcon name="bookmark" />
					<span class="row-label">{t('currentPage')}</span>
				</span>
				<span class="row-right">
					<span class="row-value strong">{$settings.last_page}</span>
					<span class="chevron" class:open={openRow === 'page'}></span>
				</span>
			</button>
			{#if openRow === 'page'}
				<div class="editor page-editor">
					<!-- The input closes this editor on blur, which would unmount these
					     buttons before their click lands. Swallowing pointerdown keeps
					     focus on the input, so blur fires only on a real exit. -->
					<button
						type="button"
						class="step"
						on:pointerdown|preventDefault
						on:click={() => stepPage(-1)}
						disabled={$isLoading || $settings.last_page <= 1}
						aria-label="{t('currentPage')} −1"
					>−</button>
					<!-- svelte-ignore a11y-autofocus -->
					<input
						class="text-input page-input"
						type="number"
						inputmode="numeric"
						min="1"
						max={TOTAL_PAGES}
						autofocus
						bind:value={pageInputValue}
						on:blur={commitPage}
						on:keydown={onEnter}
						aria-label={t('currentPage')}
					/>
					<button
						type="button"
						class="step"
						on:pointerdown|preventDefault
						on:click={() => stepPage(1)}
						disabled={$isLoading || $settings.last_page >= TOTAL_PAGES}
						aria-label="{t('currentPage')} +1"
					>+</button>
				</div>
			{/if}
		</div>
	</div>

	<!-- Reminders, and which prayers carry them -->
	<div class="group tight">
		<div class="row">
			<span class="row-left">
				<RowIcon name="bell" />
				<span class="row-label">{t('receiveReminders')}</span>
			</span>
			<button
				type="button"
				class="toggle"
				class:on={$settings.is_active}
				on:click={() => updateSetting('is_active', !$settings.is_active)}
				disabled={$isLoading}
				aria-pressed={$settings.is_active}
				aria-label={t('receiveReminders')}
			>
				<span class="knob"></span>
			</button>
		</div>

		<!-- Five chips instead of five toggle rows: the whole schedule reads at a
		     glance, and it fades out with the switch above it rather than vanishing. -->
		<div class="chips" class:muted={!$settings.is_active}>
			{#each prayers as prayer}
				<button
					type="button"
					class="chip"
					class:on={$settings.enabled_prayers.includes(prayer.id)}
					on:click={() => handlePrayerTap(prayer.id)}
					disabled={$isLoading || !$settings.is_active}
					aria-pressed={$settings.enabled_prayers.includes(prayer.id)}
				>
					{t(prayer.key)}
				</button>
			{/each}
		</div>
	</div>

	<!-- Mushaf theme -->
	<div class="group last">
		<div class="row">
			<span class="row-left">
				<RowIcon name="moon" />
				<span class="row-label">{t('theme')}</span>
			</span>
			<div class="segment" role="radiogroup" aria-label={t('theme')}>
				{#each themes as theme}
					<button
						type="button"
						class="segment-option"
						class:selected={$settings.theme === theme.id}
						role="radio"
						aria-checked={$settings.theme === theme.id}
						disabled={$isLoading}
						on:click={() => updateSetting('theme', theme.id)}
					>
						{t(theme.key)}
					</button>
				{/each}
			</div>
		</div>
	</div>
</div>

<style>
	.settings {
		display: flex;
		flex-direction: column;
		padding: 0 24px;
	}

	/* Groups are separated by space alone. No cards, no rules: the labels and
	   their values sit directly on the page, the way a printed list would. */
	.group {
		display: flex;
		flex-direction: column;
		padding-top: 24px;
	}

	.group.tight {
		gap: 10px;
	}

	.group.last {
		padding-bottom: 40px;
	}

	.row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		width: 100%;
		min-height: 52px;
		padding: 0;
		border: none;
		background: none;
		font-family: inherit;
		text-align: left;
		color: inherit;
		-webkit-tap-highlight-color: transparent;
	}

	.row.tall {
		min-height: 56px;
	}

	button.row {
		cursor: pointer;
	}

	button.row:disabled {
		opacity: 0.5;
		cursor: not-allowed;
	}

	button.row:active .row-label {
		opacity: 0.55;
	}

	/* The label yields first. Controls on the right have a fixed job and a fixed
	   size; a long translation must not push them off the row. */
	.row-left {
		display: flex;
		align-items: center;
		gap: 12px;
		min-width: 0;
		flex: 1 1 auto;
	}

	.row-right {
		display: flex;
		align-items: center;
		gap: 8px;
		min-width: 0;
		flex: 0 1 auto;
	}

	.row-label {
		font-size: 17px;
		line-height: 22px;
		letter-spacing: -0.025em;
		color: var(--color-ink);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.row-value {
		font-size: 17px;
		line-height: 22px;
		letter-spacing: -0.025em;
		color: var(--color-muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.row-value.strong {
		font-weight: 600;
		color: var(--color-ink);
		font-variant-numeric: tabular-nums;
	}

	.chevron {
		width: 8px;
		height: 14px;
		flex-shrink: 0;
		border-right: 2px solid var(--color-faint);
		border-bottom: 2px solid var(--color-faint);
		border-radius: 1px;
		transform: rotate(-45deg);
		transition: transform 0.2s ease;
	}

	.chevron.open {
		transform: rotate(45deg);
	}

	.editor {
		display: flex;
		align-items: center;
		gap: 8px;
		padding-bottom: 12px;
	}

	.page-editor {
		justify-content: flex-end;
	}

	.text-input {
		flex: 1;
		min-width: 0;
		min-height: 44px;
		padding: 0 14px;
		border-radius: 12px;
		border: 1px solid var(--color-border);
		background: var(--color-surface);
		box-shadow: var(--well);
		color: var(--color-ink);
		font-family: inherit;
		font-size: 17px;
		letter-spacing: -0.025em;
		-webkit-appearance: none;
		appearance: none;
	}

	.text-input:focus {
		border-color: var(--color-accent);
	}

	/* Drop the ring only for pointer focus. Keyboard focus keeps the global
	   :focus-visible outline — an accent border alone is too quiet to navigate by. */
	.text-input:focus:not(:focus-visible) {
		outline: none;
	}

	.page-input {
		flex: 0 0 96px;
		text-align: center;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}

	/* Firefox and WebKit spinners fight the ± buttons for the same job. */
	.page-input::-webkit-outer-spin-button,
	.page-input::-webkit-inner-spin-button {
		-webkit-appearance: none;
		margin: 0;
	}

	.page-input {
		-moz-appearance: textfield;
		appearance: textfield;
	}

	.stepper {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-shrink: 0;
	}

	.step {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 38px;
		height: 38px;
		flex-shrink: 0;
		border-radius: 12px;
		border: 1px solid var(--color-border);
		background: var(--color-surface);
		box-shadow: var(--lift-1);
		color: var(--color-ink);
		font-family: inherit;
		font-size: 20px;
		font-weight: 500;
		line-height: 1;
		cursor: pointer;
		-webkit-tap-highlight-color: transparent;
	}

	.step:active:not(:disabled) {
		transform: scale(0.94);
	}

	.step:disabled {
		opacity: 0.4;
		cursor: not-allowed;
	}

	.step-value {
		min-width: 24px;
		text-align: center;
		font-size: 20px;
		font-weight: 700;
		line-height: 24px;
		color: var(--color-ink);
		font-variant-numeric: tabular-nums;
	}

	.toggle {
		position: relative;
		width: 51px;
		height: 31px;
		flex-shrink: 0;
		border: none;
		border-radius: 31px;
		background: var(--track);
		box-shadow: var(--well);
		cursor: pointer;
		transition: background 0.25s ease;
		-webkit-tap-highlight-color: transparent;
	}

	/* 51×31 visually, 67×45 to the thumb. */
	.toggle::after {
		content: '';
		position: absolute;
		inset: -7px -8px;
	}

	.toggle.on {
		background: var(--color-accent);
	}

	.toggle:disabled {
		opacity: 0.5;
		cursor: not-allowed;
	}

	.knob {
		position: absolute;
		top: 2px;
		left: 2px;
		width: 27px;
		height: 27px;
		border-radius: 50%;
		background: var(--color-surface);
		box-shadow: 0 2px 3px rgba(40, 30, 10, 0.25);
		transition: transform 0.25s ease;
	}

	.toggle.on .knob {
		transform: translateX(20px);
	}

	.chips {
		display: flex;
		gap: 6px;
		transition: opacity 0.2s ease;
	}

	.chips.muted {
		opacity: 0.45;
	}

	.chip {
		flex: 1 1 0;
		min-width: 0;
		min-height: 42px;
		padding: 0 4px;
		border-radius: 12px;
		border: 1px solid var(--color-border);
		background: var(--color-surface);
		box-shadow: var(--lift-1);
		color: var(--color-muted);
		font-family: inherit;
		font-size: 13px;
		font-weight: 500;
		line-height: 16px;
		cursor: pointer;
		-webkit-tap-highlight-color: transparent;
	}

	.chip.on {
		border-color: transparent;
		background: var(--color-accent);
		box-shadow: var(--lift-accent);
		color: var(--color-surface);
		font-weight: 600;
	}

	.chip:active:not(:disabled) {
		transform: scale(0.97);
	}

	.chip:disabled {
		cursor: not-allowed;
	}

	.segment {
		display: flex;
		gap: 2px;
		padding: 3px;
		border-radius: 12px;
		background: var(--track);
		box-shadow: var(--well);
		flex-shrink: 0;
	}

	.segment.wide {
		width: 100%;
	}

	.segment-option {
		flex: 1 1 auto;
		min-width: 0;
		padding: 6px 12px;
		border: none;
		border-radius: 9px;
		background: transparent;
		color: var(--color-muted);
		font-family: inherit;
		font-size: 13px;
		font-weight: 500;
		line-height: 16px;
		white-space: nowrap;
		cursor: pointer;
		-webkit-tap-highlight-color: transparent;
	}

	/* The selected pill is the only filled thing in the row, so it needs no
	   border to be found. */
	.segment-option.selected {
		background: var(--color-accent);
		color: var(--color-surface);
		font-weight: 600;
		box-shadow: 0 1px 3px rgba(125, 42, 53, 0.35);
	}

	.segment.wide .segment-option {
		min-height: 40px;
	}

	.segment-option:disabled {
		cursor: not-allowed;
	}

	.toast-error {
		position: fixed;
		bottom: 24px;
		left: 50%;
		transform: translateX(-50%);
		padding: 12px 24px;
		border-radius: 12px;
		background: var(--accent-danger);
		color: #fff;
		font-size: 15px;
		font-weight: 500;
		z-index: 1001;
		box-shadow: var(--shadow-secondary);
		animation: toast-in 0.3s ease;
	}

	@keyframes toast-in {
		from {
			opacity: 0;
			transform: translateX(-50%) translateY(20px);
		}
		to {
			opacity: 1;
			transform: translateX(-50%) translateY(0);
		}
	}
</style>
