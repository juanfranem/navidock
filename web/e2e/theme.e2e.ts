import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US' });

const LIGHT_BG = 'rgb(246, 247, 249)'; // #f6f7f9
const DARK_BG = 'rgb(18, 20, 24)'; // #121418
const RED = 'rgb(255, 0, 0)';

async function seedTheme(request: APIRequestContext, theme?: object) {
	const doc = JSON.parse(fixture('config.json')) as Record<string, unknown>;
	if (theme) doc.settings = { theme };
	await seed(request, JSON.stringify(doc));
}

const bodyBg = (page: Page) =>
	page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor);
const editButton = (page: Page) => page.getByRole('button', { name: 'Edit', exact: true });
const editBg = (page: Page) =>
	editButton(page).evaluate((el) => getComputedStyle(el).backgroundColor);

test('a saved mode wins over the system scheme', async ({ page, request }) => {
	await seedTheme(request, { mode: 'dark' });
	await page.emulateMedia({ colorScheme: 'light' });
	await page.goto('/');
	await expect(editButton(page)).toBeEnabled();
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
});

test('without a mode the system scheme decides', async ({ page, request }) => {
	await seedTheme(request);
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.goto('/');
	await expect(editButton(page)).toBeEnabled();
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
	await page.emulateMedia({ colorScheme: 'light' });
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);
});

test('a colour applies to its own scheme only', async ({ page, request }) => {
	await seedTheme(request, { light: { accent: '#ff0000' } });
	await page.emulateMedia({ colorScheme: 'light' });
	await page.goto('/');
	await expect.poll(() => editBg(page)).toBe(RED);
	await page.emulateMedia({ colorScheme: 'dark' });
	await expect.poll(() => editBg(page)).not.toBe(RED);
});

test('the theme dialog previews, saves and cancels', async ({ page, request }) => {
	await seedTheme(request);
	await page.emulateMedia({ colorScheme: 'light' });
	await page.goto('/');
	await editButton(page).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });

	// Cancel puts the previous theme back.
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	let dlg = page.getByRole('dialog', { name: 'Theme' });
	await dlg.getByRole('radio', { name: 'Dark' }).check();
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
	await dlg.getByRole('button', { name: 'Cancel' }).click();
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);

	// Applied to the draft, then edit mode cancelled: the saved theme is back.
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	dlg = page.getByRole('dialog', { name: 'Theme' });
	await dlg.getByRole('radio', { name: 'Dark' }).check();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
	page.once('dialog', (d) => void d.accept()); // "discard changes?"
	await toolbar.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);
	await editButton(page).click();

	// Live preview, then Apply + Save persists it.
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	dlg = page.getByRole('dialog', { name: 'Theme' });
	await dlg
		.getByRole('group', { name: 'Light colours' })
		.getByLabel('Background', { exact: true })
		.fill('#ff0000');
	await expect.poll(() => bodyBg(page)).toBe(RED);
	const reset = dlg.getByRole('button', {
		name: 'Reset Background (Light colours) to the default'
	});
	await expect(reset).toBeEnabled();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const doc = (await (await request.get('/api/config')).json()) as {
		version: number;
		settings?: unknown;
	};
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(doc.settings).toEqual({ theme: { light: { bg: '#ff0000' } } });
	await page.reload();
	await expect.poll(() => bodyBg(page)).toBe(RED);

	// "Default" removes the colour, and an empty theme leaves the file.
	await editButton(page).click();
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	await page
		.getByRole('button', { name: 'Reset Background (Light colours) to the default' })
		.click();
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);
	// The reset button disables itself, so focus moves to its colour input.
	await expect(
		page.getByRole('group', { name: 'Light colours' }).getByLabel('Background', { exact: true })
	).toBeFocused();
	await page.getByRole('dialog', { name: 'Theme' }).getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	const after = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(after).not.toHaveProperty('settings');
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the theme dialog is translated', async ({ page, request }) => {
		await seedTheme(request);
		await page.goto('/');
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page.getByRole('button', { name: 'Tema' }).click();
		const dlg = page.getByRole('dialog', { name: 'Tema' });
		await expect(dlg.getByRole('radio', { name: 'Automático (según el sistema)' })).toBeChecked();
		await expect(dlg.getByRole('group', { name: 'Colores oscuros' })).toBeVisible();
	});
});
