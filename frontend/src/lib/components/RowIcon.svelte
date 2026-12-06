<script lang="ts">
	// The row glyphs from the Paper file. Kept as one switch rather than an icon
	// dependency: six paths do not need a library.
	export let name: 'pin' | 'globe' | 'book' | 'bookmark' | 'bell' | 'moon';
</script>

<svg
	width="20"
	height="20"
	viewBox="0 0 24 24"
	fill="none"
	stroke="var(--color-muted)"
	stroke-width="1.8"
	aria-hidden="true"
>
	{#if name === 'pin'}
		<path d="M12 21s-7-5.5-7-11a7 7 0 1 1 14 0c0 5.5-7 11-7 11z" stroke-linecap="round" stroke-linejoin="round" />
		<circle cx="12" cy="10" r="2.6" />
	{:else if name === 'globe'}
		<circle cx="12" cy="12" r="9" />
		<path
			d="M3 12h18M12 3c2.5 2.6 3.8 5.7 3.8 9S14.5 18.4 12 21M12 3C9.5 5.6 8.2 8.7 8.2 12s1.3 6.4 3.8 9"
			stroke-linecap="round"
		/>
	{:else if name === 'book'}
		<path
			d="M12 5.5C10.5 4 8.5 3.5 6 3.5c-1.2 0-2.3.2-3 .5v15c.7-.3 1.8-.5 3-.5 2.5 0 4.5.5 6 2 1.5-1.5 3.5-2 6-2 1.2 0 2.3.2 3 .5v-15c-.7-.3-1.8-.5-3-.5-2.5 0-4.5.5-6 2z"
			stroke-linejoin="round"
		/>
		<path d="M12 5.5V20.5" />
	{:else if name === 'bookmark'}
		<path d="M6 3h12a1 1 0 0 1 1 1v17l-7-4-7 4V4a1 1 0 0 1 1-1z" stroke-linejoin="round" />
	{:else if name === 'bell'}
		<path d="M18 9a6 6 0 1 0-12 0c0 6-2.5 7.5-2.5 7.5h17S18 15 18 9z" stroke-linecap="round" stroke-linejoin="round" />
		<path d="M10.3 20.5a2 2 0 0 0 3.4 0" stroke-linecap="round" />
	{:else if name === 'moon'}
		<path d="M21 12.8A8.5 8.5 0 1 1 11.2 3a6.6 6.6 0 0 0 9.8 9.8z" stroke-linecap="round" stroke-linejoin="round" />
	{/if}
</svg>

<style>
	svg {
		flex-shrink: 0;
	}
</style>
