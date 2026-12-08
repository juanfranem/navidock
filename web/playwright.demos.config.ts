import { defineConfig } from '@playwright/test';
import screenshots from './playwright.screenshots.config';

// The documentation demo recordings (ADR 0056, `npm run demos`): the same
// server, port and empty data dir as the screenshots, another script.
// Retried in CI only: there it is a smoke test inside the e2e job, which a
// release also runs, and one slow frame must not block either.
export default defineConfig({
	...screenshots,
	testMatch: 'demos.ts',
	timeout: 120_000,
	retries: process.env.CI ? 2 : 0
});
