import { defineConfig } from '@playwright/test';
import os from 'node:os';
import path from 'node:path';

// E2E tests run against the real Go binary serving the embedded build,
// so `npm run build` must run first (see `make e2e`). The server keeps its
// config in a temp dir; tests reset it through the API (e2e/helpers.ts).
const addr = '127.0.0.1:4173';
const dataDir = path.join(os.tmpdir(), 'navidock-e2e');

export default defineConfig({
	testDir: 'e2e',
	testMatch: '**/*.e2e.ts',
	// One server, one config document: tests must not run in parallel.
	workers: 1,
	fullyParallel: false,
	use: { baseURL: `http://${addr}` },
	webServer: {
		command: 'go run ./cmd/navidock',
		cwd: '..',
		// The browser connects from 127.0.0.1, so it acts as the trusted proxy:
		// tests that send X-Test-User sign in as that user (M3d).
		env: {
			NAVIDOCK_ADDR: addr,
			NAVIDOCK_DATA_DIR: dataDir,
			NAVIDOCK_TRUSTED_PROXIES: '127.0.0.1',
			NAVIDOCK_AUTH_HEADER: 'X-Test-User'
		},
		url: `http://${addr}/api/health`,
		reuseExistingServer: !process.env.CI,
		timeout: 120_000
	}
});
