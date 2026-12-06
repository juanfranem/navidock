import { defineConfig } from '@playwright/test';

// Smoke tests run against the real Go binary serving the embedded build,
// so `npm run build` must run first (see `make e2e`).
const addr = '127.0.0.1:4173';

export default defineConfig({
	testDir: 'e2e',
	testMatch: '**/*.e2e.ts',
	use: { baseURL: `http://${addr}` },
	webServer: {
		command: 'go run ./cmd/navidock',
		cwd: '..',
		env: { NAVIDOCK_ADDR: addr },
		url: `http://${addr}/api/health`,
		reuseExistingServer: !process.env.CI,
		timeout: 120_000
	}
});
