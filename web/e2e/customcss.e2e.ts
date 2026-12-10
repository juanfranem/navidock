import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US' });

const CSS = 'body { background: rgb(1, 2, 3) }';
const CUSTOM = 'rgb(1, 2, 3)';

async function seedCss(request: APIRequestContext, customCss?: string) {
	const doc = JSON.parse(fixture('config.json')) as Record<string, unknown>;
	if (customCss !== undefined) doc.settings = { customCss };
	await seed(request, JSON.stringify(doc));
}

const bodyBg = (page: Page) =>
	page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor);
const cssLink = (page: Page) => page.locator('link[rel="stylesheet"][href^="/api/custom.css"]');
const editButton = (page: Page) => page.getByRole('button', { name: 'Edit', exact: true });

test('saved custom CSS is linked and applied', async ({ page, request }) => {
	await seedCss(request, CSS);
	await page.goto('/');
	await expect(cssLink(page)).toHaveCount(1);
	await expect.poll(() => bodyBg(page)).toBe(CUSTOM);
});

test('safe mode skips custom CSS and says so', async ({ page, request }) => {
	await seedCss(request, CSS);
	await page.goto('/?safe');
	const notice = page.getByRole('status').filter({ hasText: 'Safe mode' });
	await expect(notice).toBeVisible();
	await expect(editButton(page)).toBeEnabled();
	await expect(cssLink(page)).toHaveCount(0);
	expect(await bodyBg(page)).not.toBe(CUSTOM);

	// Still in safe mode on another board; edit mode opens.
	await page.getByRole('navigation', { name: 'Boards' }).getByRole('link', { name: 'Lab' }).click();
	await expect(page).toHaveURL(/\/b\/lab/);
	await expect(notice).toBeVisible();
	await expect(cssLink(page)).toHaveCount(0);
	await editButton(page).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
});

test('custom CSS is edited in a dialog and removed when emptied', async ({ page, request }) => {
	await seedCss(request);
	await page.goto('/');
	await expect(cssLink(page)).toHaveCount(0);
	await editButton(page).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });

	await toolbar.getByRole('button', { name: 'Custom CSS' }).click();
	let dlg = page.getByRole('dialog', { name: 'Custom CSS' });
	await dlg.getByLabel('CSS', { exact: true }).fill('x'.repeat(64 * 1024 + 1));
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toContainText('too long');
	await expect(dlg.getByLabel('CSS', { exact: true })).toBeFocused();

	await dlg.getByLabel('CSS', { exact: true }).fill(CSS);
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	await expect(cssLink(page)).toHaveCount(1);
	await expect.poll(() => bodyBg(page)).toBe(CUSTOM);
	let doc = (await (await request.get('/api/config')).json()) as {
		version: number;
		settings?: unknown;
	};
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(doc.settings).toEqual({ customCss: CSS });

	await editButton(page).click();
	await toolbar.getByRole('button', { name: 'Custom CSS' }).click();
	dlg = page.getByRole('dialog', { name: 'Custom CSS' });
	await expect(dlg.getByLabel('CSS', { exact: true })).toHaveValue(CSS);
	await dlg.getByLabel('CSS', { exact: true }).fill('');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	await expect(cssLink(page)).toHaveCount(0);
	await expect.poll(() => bodyBg(page)).not.toBe(CUSTOM);
	doc = (await (await request.get('/api/config')).json()) as typeof doc;
	expect(doc).not.toHaveProperty('settings');
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('safe mode and the dialog are translated', async ({ page, request }) => {
		await seedCss(request, CSS);
		await page.goto('/?safe');
		await expect(page.getByRole('status').filter({ hasText: 'Modo seguro' })).toBeVisible();
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page.getByRole('button', { name: 'CSS personalizado' }).click();
		await expect(
			page.getByRole('dialog', { name: 'CSS personalizado' }).getByLabel('CSS', { exact: true })
		).toHaveValue(CSS);
	});
});

test('custom CSS wins over the built-in shadow and type tokens', async ({ page, request }) => {
	await seedCss(request, ':root { --card-shadow: none; --text-lg: 31px; }');
	await page.goto('/');
	await expect(cssLink(page)).toHaveCount(1);
	const style = (sel: string, prop: 'boxShadow' | 'fontSize') =>
		page
			.locator(sel)
			.first()
			.evaluate((el, p) => getComputedStyle(el)[p], prop);
	await expect.poll(() => style('.card-face', 'boxShadow')).toBe('none');
	await expect.poll(() => style('section h2', 'fontSize')).toBe('31px');
});
