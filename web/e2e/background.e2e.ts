import type { Page } from '@playwright/test';
import path from 'node:path';
import { expect, fixture, openSettings, seed, test } from './helpers';

test.use({ locale: 'en-US' });

const USER = 'admin';
const PASSWORD = 'password1';
const file = (name: string) => path.join(import.meta.dirname, 'fixtures', name);

async function loginOff(request: Page['request']) {
	const body = { enabled: false, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', { data: body });
	}
	if (!res.ok()) throw new Error(`turning login off failed: ${res.status()}`);
}

test.beforeEach(async ({ request }) => {
	await loginOff(request);
	await request.delete('/api/background');
	await seed(request, fixture('config.json'));
});

test.afterEach(async ({ page }) => {
	await loginOff(page.request);
	await page.request.delete('/api/background');
});

const panel = (page: Page) => page.locator('section.content');
const input = (page: Page) => page.getByTestId('background-file');
const root = (page: Page) => page.locator('html');
const pageVar = (page: Page) =>
	page.evaluate(() => document.documentElement.style.getPropertyValue('--page-picture'));
const version = async (page: Page) => /v=([0-9a-f]{16})/.exec(await pageVar(page))?.[1] ?? '';

test('a fresh install loads without asking for a picture', async ({ page }) => {
	const requests: string[] = [];
	const errors: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/background')) requests.push(r.url());
	});
	// The demo board has one card whose icon is deliberately missing; the browser
	// logs that as a console error without a URL, so failed requests are checked
	// by address instead.
	page.on('console', (m) => {
		if (m.type() === 'error' && !m.text().startsWith('Failed to load resource'))
			errors.push(m.text());
	});
	page.on('requestfailed', (r) => {
		if (!r.url().endsWith('/missing-icon.png')) errors.push(`failed: ${r.url()}`);
	});
	page.on('response', (r) => {
		if (r.status() >= 400 && !r.url().endsWith('/missing-icon.png'))
			errors.push(`${r.status()}: ${r.url()}`);
	});
	await page.goto('/');
	await expect(page.getByRole('navigation', { name: 'Boards' })).toBeVisible();
	await expect(root(page)).not.toHaveAttribute('data-nd-picture', /.*/);
	expect(requests).toEqual([]);
	expect(errors).toEqual([]);
});

test('upload, replace and remove a picture without pressing Save', async ({ page, browser }) => {
	await openSettings(page, 'appearance');
	const p = panel(page);
	await expect(p.getByRole('button', { name: 'Upload' })).toBeVisible();
	await expect(p.getByTestId('background-hint')).toHaveCount(0);

	await input(page).setInputFiles(file('background.png'));
	await expect(p.getByRole('status').filter({ hasText: 'Picture saved' })).toBeVisible();
	await expect(root(page)).toHaveAttribute('data-nd-picture', '');
	await expect(p.getByRole('img', { name: 'Current background picture' })).toHaveAttribute(
		'src',
		/^\/api\/background\?v=[0-9a-f]{16}$/
	);
	await expect(p.getByTestId('background-hint')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	const first = await version(page);
	expect(first).not.toBe('');

	// The page background really is the picture.
	await expect
		.poll(() => page.locator('body').evaluate((el) => getComputedStyle(el).backgroundImage))
		.toContain('/api/background?v=' + first);

	await page.reload();
	await expect(root(page)).toHaveAttribute('data-nd-picture', '');
	expect(await version(page)).toBe(first);

	// A guest sees it too when guest access is on.
	const on = await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	expect(on.ok()).toBe(true);
	const guest = await browser.newContext({ baseURL: new URL(page.url()).origin });
	const gp = await guest.newPage();
	await gp.goto('/');
	await expect(gp.locator('html')).toHaveAttribute('data-nd-picture', '');
	expect(await version(gp)).toBe(first);
	await guest.close();
	await loginOff(page.request);

	await openSettings(page, 'appearance');
	await expect(p.getByRole('button', { name: 'Replace' })).toBeVisible();
	await input(page).setInputFiles(file('background-2.jpg'));
	await expect.poll(() => version(page)).not.toBe(first);
	const second = await version(page);
	expect(second).toMatch(/^[0-9a-f]{16}$/);

	await p.getByRole('button', { name: 'Remove' }).click();
	await expect(p.getByRole('status').filter({ hasText: 'Picture removed' })).toBeVisible();
	await expect(root(page)).not.toHaveAttribute('data-nd-picture', /.*/);
	await expect(p.getByRole('button', { name: 'Upload' })).toBeVisible();
	await expect(p.getByTestId('background-hint')).toHaveCount(0);
	expect((await page.request.get('/api/background')).status()).toBe(404);
});

test('a wrong type or a too large file shows the error and changes nothing', async ({ page }) => {
	await openSettings(page, 'appearance');
	const p = panel(page);
	const status = p.locator('fieldset.picture').getByRole('status');

	await input(page).setInputFiles(file('background.svg'));
	await expect(status).toHaveText('That file is not a PNG, JPEG or WebP picture.');
	await input(page).setInputFiles({
		name: 'big.png',
		mimeType: 'image/png',
		buffer: Buffer.alloc(5 * 1024 * 1024 + 1)
	});
	await expect(status).toHaveText('That picture is larger than 5 MB.');
	await expect(root(page)).not.toHaveAttribute('data-nd-picture', /.*/);
	expect((await page.request.get('/api/background')).status()).toBe(404);
});

test('the control is only on the Appearance panel and is translated', async ({ page }) => {
	await openSettings(page, 'general');
	await expect(page.getByTestId('background-file')).toHaveCount(0);
	await openSettings(page, 'appearance');
	await expect(page.getByTestId('background-file')).toHaveCount(1);
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the panel is translated', async ({ page }) => {
		await page.goto('/settings/appearance');
		await expect(page.getByText('Imagen de fondo', { exact: true })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Subir' })).toBeVisible();
	});
});
