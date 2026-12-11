import {
	test as base,
	expect,
	type APIRequestContext,
	type Locator,
	type Page
} from '@playwright/test';
import { readFileSync } from 'node:fs';
import path from 'node:path';

/**
 * The config schema version the server writes (Go config.CurrentVersion).
 * Bump it together with the Go constant; tests compare against it instead of
 * repeating the number.
 */
export const SCHEMA_VERSION = 18;

/**
 * The page's own alerts. The toast alert region is always in the DOM (so screen
 * readers announce its first message), so a bare `getByRole('alert')` would match it too.
 */
export function alerts(page: Page): Locator {
	return page.getByRole('alert').and(page.locator(':not([data-testid="toasts-error"])'));
}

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
 * Turns "Allow actions" on for every connection, as the signed-in admin does
 * after enabling login: turning login on switches them all off (issue #165).
 */
export async function allowAllActions(request: APIRequestContext): Promise<void> {
	const current = await request.get('/api/config');
	const doc = JSON.parse(await current.text()) as { connections?: { allowActions?: boolean }[] };
	for (const c of doc.connections ?? []) c.allowActions = true;
	const res = await request.put('/api/config', {
		data: JSON.stringify(doc),
		headers: { 'Content-Type': 'application/json', 'If-Match': current.headers()['etag'] }
	});
	if (!res.ok()) throw new Error(`allowing actions failed: ${res.status()} ${await res.text()}`);
}

/**
 * Opens a settings section (ADR 0088) and waits for its panel and the editor
 * behind it (the Save button is there once the draft exists).
 */
export async function openSettings(
	page: Page,
	section: 'general' | 'appearance' | 'css' | 'connections' | 'users' | 'plugins' = 'general'
): Promise<void> {
	await page.goto(`/settings/${section}`);
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
}

/**
 * From the board's edit toolbar, opens the settings page's Connections section
 * (the draft is kept) and returns its panel.
 */
export async function openConnections(page: Page): Promise<Locator> {
	await page
		.getByRole('toolbar', { name: 'Edit mode' })
		.getByRole('link', { name: 'Settings' })
		.click();
	await page
		.getByRole('navigation', { name: 'Settings sections' })
		.getByRole('link', { name: 'Connections' })
		.click();
	await expect(page.getByRole('heading', { level: 1, name: 'Connections' })).toBeVisible();
	return page.locator('section.content');
}

/** A service's tile in the Connections grid (the first one: a connected service also shows under "Your connections"). */
function serviceTile(page: Page, service: string): Locator {
	const escaped = service.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
	return page
		.locator('section.content')
		.getByTestId('service-tile')
		.filter({ has: page.locator('strong', { hasText: new RegExp(`^${escaped}$`) }) })
		.first();
}

/**
 * Starts a new connection from the Connections grid: the service's tile, then
 * "Add another" when it already has connections. The form dialog is open after.
 */
export async function chooseService(page: Page, service: string): Promise<void> {
	const tile = serviceTile(page, service);
	const connected = (await tile.getAttribute('data-status')) !== 'none';
	await tile.click();
	if (connected) await page.getByRole('button', { name: 'Add another' }).click();
}

/**
 * Chooses a card in the two-step "Add card" picker (M22h): a basic card at once,
 * otherwise the service that offers it (found by searching for the card's name),
 * then the card. `picker` is the "What kind of card?" dialog.
 */
export async function pickCard(
	picker: Locator,
	name: string | RegExp,
	options: { exact?: boolean } = {}
): Promise<void> {
	const button = picker.getByRole('button', { name, ...options });
	const cards = button.and(picker.locator('button.card'));
	// Already in a service's cards (step 2).
	if ((await cards.count()) > 0) return cards.first().click();
	const basic = button.and(picker.locator('button:not(.svc, .card, .back, .cancel)'));
	if ((await basic.count()) > 0) return basic.first().click();
	if (typeof name === 'string') {
		// Typing lists the matching cards at once.
		await picker.getByRole('searchbox').fill(name);
		if ((await cards.count()) > 0) return cards.first().click();
	}
	const tiles = picker.locator('button.svc');
	const n = await tiles.count();
	for (let i = 0; i < n; i++) {
		await tiles.nth(i).click();
		if (!(await picker.isVisible())) return; // a service with one card opened its form
		if ((await cards.count()) > 0) return cards.first().click();
		await picker.getByRole('button', { name: 'Back' }).click();
	}
	throw new Error(`no card ${String(name)} in the picker`);
}

/** Opens a connected service's detail, checks it lists a connection (with `text`, if given) and closes it. */
export async function expectConnection(page: Page, service: string, text?: string): Promise<void> {
	await serviceTile(page, service).click();
	const detail = page.getByRole('dialog', { name: service });
	const rows = detail.getByTestId('connection');
	await expect(text ? rows.filter({ hasText: text }).first() : rows.first()).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(detail).toHaveCount(0);
}

/** Back from the settings page to the first board; the edit toolbar is still there if the draft changed. */
export async function closeConnections(page: Page): Promise<void> {
	await page.getByRole('navigation', { name: 'Boards' }).getByRole('link').first().click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

/**
 * The Playwright test, failing any test in which the browser blocks
 * something because of the Content-Security-Policy (M1e, AC5), as reported
 * on the console by Chromium and by the page's securitypolicyviolation event.
 */
export const test = base.extend<{ cspGuard: void }>({
	cspGuard: [
		async ({ page }, use) => {
			const violations: string[] = [];
			// Report the DOM event too, so the guard does not rely on the
			// browser's console wording alone.
			await page.addInitScript(() => {
				addEventListener('securitypolicyviolation', (e) =>
					console.error(`Content Security Policy: ${e.violatedDirective} ${e.blockedURI}`)
				);
			});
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

/**
 * Picks a card's size on the editor's grid, keeping the width or the height
 * that is not given (M22j).
 */
export async function setSize(dialog: Locator, size: { w?: number; h?: number }) {
	const current = await dialog.getByRole('radio', { checked: true }).getAttribute('aria-label');
	const [cw, ch] = current!.split(' × ').map(Number);
	await dialog.getByRole('radio', { name: `${size.w ?? cw} × ${size.h ?? ch}` }).click();
}
