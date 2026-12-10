import { defineConfig } from '@playwright/test';
import { port as e2ePort } from './e2e/server';

// The documentation site check (ADR 0056, `npm run docs:check`): the site
// built by `make docs` into ../site, served as static files, opened in a
// browser. Its diagrams are drawn by Mermaid, which the site loads from a
// CDN, so this check needs the network.

const port = e2ePort + 3000;
const origin = `http://127.0.0.1:${port}`;

export default defineConfig({
	testDir: 'docs-site',
	testMatch: 'site.ts',
	workers: 1,
	retries: process.env.CI ? 1 : 0,
	reporter: process.env.CI ? 'list' : 'line',
	use: { baseURL: origin, reducedMotion: 'reduce' },
	webServer: {
		command: 'node docs-site/serve.mjs',
		env: { PORT: String(port) },
		url: origin,
		reuseExistingServer: false,
		timeout: 30_000
	}
});
