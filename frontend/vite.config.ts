import { sveltekit } from '@sveltejs/kit/vite';
// vitest's defineConfig is vite's plus the `test` block — vite's own overload
// rejects it and svelte-check fails the build.
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [sveltekit()],
	server: {
		port: 3000,
		host: true
	},
	preview: {
		port: 3000,
		host: true
	},
	test: {
		// The suite covers the pure logic pulled out of the components, so it
		// needs no DOM. Add an environment here if a render test ever lands.
		environment: 'node',
		include: ['src/**/*.{test,spec}.{js,ts}']
	}
});
