import { test as base, expect, type APIRequestContext } from '@playwright/test';
import { readFileSync } from 'node:fs';
import path from 'node:path';

export function fixture(name: string): string {
	return readFileSync(path.join(import.meta.dirname, 'fixtures', name), 'utf8');
}

/** Replaces the server's config with body (a JSON string). */
export async function seed(request: APIRequestContext, body: string): Promise<void> {
	const current = await request.get('/api/config');
	const etag = current.headers()['etag'];
	const res = await request.put('/api/config', {
		data: body,
		headers: { 'Content-Type': 'application/json', 'If-Match': etag }
	});
	if (!res.ok()) throw new Error(`seed failed: ${res.status()} ${await res.text()}`);
}

/**
 * The Playwright test, failing any test in which the browser blocks
 * something because of the Content-Security-Policy (M1e, AC5). Chromium
 * reports each violation as a console error.
 */
export const test = base.extend<{ cspGuard: void }>({
	cspGuard: [
		async ({ page }, use) => {
			const violations: string[] = [];
			page.on('console', (m) => {
				if (m.type() === 'error' && m.text().includes('Content Security Policy')) {
					violations.push(m.text());
				}
			});
			await use();
			expect(violations, 'CSP violations').toEqual([]);
		},
		{ auto: true }
	]
});

export { expect };
