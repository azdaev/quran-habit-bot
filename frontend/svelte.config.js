import adapter from '@sveltejs/adapter-static';

/** @type {import('@sveltejs/kit').Config} */
const config = {
	kit: {
		// Use static adapter for deployment
		adapter: adapter({
			pages: 'build',
			assets: 'build',
			fallback: 'index.html',
			precompress: false,
			strict: true
		}),
		
		// Prerender all pages for static deployment
		prerender: {
			handleHttpError: 'warn',
			handleMissingId: 'warn'
		},
		
		// Environment variables
		env: {
			publicPrefix: 'PUBLIC_'
		}
	}
};

export default config;