import { defineConfig } from '@playwright/test';
import screenshots from './playwright.screenshots.config';

// The documentation demo recordings (ADR 0056, `npm run demos`): the same
// server, port and empty data dir as the screenshots, another script.
export default defineConfig({ ...screenshots, testMatch: 'demos.ts', timeout: 120_000 });
