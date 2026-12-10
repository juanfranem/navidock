import { defineConfig } from 'vitest/config';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';

export default defineConfig({
	plugins: [
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// Pure SPA embedded in the Go binary: no SSR, every route falls back to index.html
			// (the Go server does the same for unknown paths, see docs/adr/0001).
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		// The card pictures live in ../docs/images/cards (ADR 0090).
		fs: { allow: ['..'] },
		// `npm run dev` talks to a backend started with `go run ./cmd/navidock`.
		proxy: { '/api': 'http://127.0.0.1:8080' }
	},
	test: {
		expect: { requireAssertions: true },
		include: ['src/**/*.{test,spec}.{js,ts}'],
		environment: 'node',
		// Inlined so that vi.mock('esm-env') reaches Svelte's frame loop in motion/tweened.svelte.spec.ts.
		server: { deps: { inline: ['svelte', 'esm-env'] } }
	}
});
