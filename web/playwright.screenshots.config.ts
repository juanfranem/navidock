import { mkdtempSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { defineConfig } from '@playwright/test';
import { port as e2ePort } from './e2e/server';

// The documentation screenshots (M9b, `npm run screenshots`): the real Go
// binary serving the embedded build (`npm run build` first), on its own port
// and an empty temp data dir, so it never touches the e2e server's data.
// Every upstream answer is canned in the browser (screenshots/shots.ts, cards.ts).

const port = e2ePort + 2000;
const origin = `http://127.0.0.1:${port}`;
// Created once by the main process; workers inherit it through the env.
process.env.NAVIDOCK_SHOTS_DATA ??= mkdtempSync(path.join(os.tmpdir(), 'navidock-shots-'));

export default defineConfig({
	testDir: 'screenshots',
	testMatch: ['shots.ts', 'cards.ts', 'examples.ts', 'styles.ts', 'views.ts'],
	workers: 1,
	fullyParallel: false,
	retries: 0,
	reporter: process.env.CI ? 'list' : 'line',
	use: {
		baseURL: origin,
		// Motion is tested in motion.e2e.ts; pictures must not depend on timing (ADR 0086).
		reducedMotion: 'reduce',
		// Software raster, whole frames, sRGB: the same pixels on every run.
		launchOptions: {
			args: ['--disable-gpu', '--disable-partial-raster', '--force-color-profile=srgb']
		}
	},
	webServer: {
		command: 'go run ./cmd/navidock',
		cwd: '..',
		env: {
			NAVIDOCK_ADDR: `127.0.0.1:${port}`,
			NAVIDOCK_DATA_DIR: process.env.NAVIDOCK_SHOTS_DATA,
			NAVIDOCK_TRUSTED_PROXIES: '127.0.0.1',
			NAVIDOCK_AUTH_HEADER: 'X-Test-User'
		},
		url: `${origin}/api/health`,
		// Always a fresh server on a fresh data dir: the shots must not depend
		// on what an earlier run left behind.
		reuseExistingServer: false,
		timeout: 120_000
	}
});
