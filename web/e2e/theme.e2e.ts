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

const editStyle = (page: Page, prop: 'borderRadius' | 'backgroundColor' | 'fontFamily') =>
	editButton(page).evaluate((el, p) => getComputedStyle(el)[p], prop);

test('a saved style changes the shape of the interface', async ({ page, request }) => {
	await seedTheme(request, { style: { corners: 'square', buttons: 'outline', font: 'mono' } });
	await page.goto('/');
	await expect.poll(() => editStyle(page, 'borderRadius')).toBe('0px');
	await expect.poll(() => editStyle(page, 'backgroundColor')).toBe('rgba(0, 0, 0, 0)');
	await expect.poll(() => editStyle(page, 'fontFamily')).toContain('monospace');
});

test('the theme dialog previews and saves style options', async ({ page, request }) => {
	await seedTheme(request);
	await page.goto('/');
	await expect.poll(() => editStyle(page, 'borderRadius')).toBe('8px');
	await editButton(page).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	const style = page.getByRole('dialog', { name: 'Theme' }).getByRole('group', { name: 'Style' });
	await style.getByLabel('Corners').selectOption({ label: 'Square' });
	await style.getByLabel('Cards').selectOption({ label: 'Raised' });
	await expect(page.locator('html')).toHaveAttribute('data-nd-corners', 'square');
	await page.getByRole('dialog', { name: 'Theme' }).getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	let doc = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(doc.settings).toEqual({ theme: { style: { corners: 'square', cards: 'raised' } } });
	await page.reload();
	await expect.poll(() => editStyle(page, 'borderRadius')).toBe('0px');

	// Back to the defaults: nothing is left in the file.
	await editButton(page).click();
	await toolbar.getByRole('button', { name: 'Theme' }).click();
	await style.getByLabel('Corners').selectOption({ label: 'Rounded' });
	await style.getByLabel('Cards').selectOption({ label: 'Flat' });
	await expect(page.locator('html')).not.toHaveAttribute('data-nd-corners');
	await page.getByRole('dialog', { name: 'Theme' }).getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	doc = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(doc).not.toHaveProperty('settings');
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
		await expect(dlg.getByRole('group', { name: 'Estilo' }).getByLabel('Esquinas')).toHaveValue(
			'rounded'
		);
		await expect(
			dlg
				.getByRole('group', { name: 'Estilo' })
				.getByLabel('Tarjetas')
				.getByRole('option', { name: 'Cristal' })
		).toHaveCount(1);
	});
});

const cardStyle = (page: Page, prop: 'boxShadow' | 'backgroundColor' | 'backdropFilter') =>
	page
		.locator('.card-face')
		.first()
		.evaluate((el, p) => getComputedStyle(el)[p], prop);

async function seedStyle(request: APIRequestContext, style: object, customCss?: string) {
	const doc = JSON.parse(fixture('config.json')) as Record<string, unknown>;
	doc.settings = { theme: { style }, ...(customCss ? { customCss } : {}) };
	await seed(request, JSON.stringify(doc));
}

test('cards have a shadow by default, a bigger one when raised, and outline is unchanged', async ({
	page,
	request
}) => {
	await seedStyle(request, {});
	await page.goto('/');
	await expect.poll(() => cardStyle(page, 'boxShadow')).not.toBe('none');
	const base = await cardStyle(page, 'boxShadow');

	await seedStyle(request, { cards: 'raised' });
	await page.goto('/');
	await expect.poll(() => cardStyle(page, 'boxShadow')).not.toBe(base);

	await seedStyle(request, { cards: 'outline' });
	await page.goto('/');
	await expect
		.poll(() => cardStyle(page, 'boxShadow'))
		.toMatch(/^rgb\(\d+, \d+, \d+\) 0px 0px 0px 1px inset$/);
});

test('glass cards are translucent and blur what is behind them', async ({ page, request }) => {
	await seedStyle(request, { cards: 'glass' });
	await page.goto('/');
	await expect.poll(() => cardStyle(page, 'backdropFilter')).not.toBe('none');
	// Chrome reports color-mix() as `color(srgb r g b / a)`, plain colours as rgba(r, g, b, a).
	const alpha = (c: string) => Number(/(?:rgba\(.*,|\/)\s*([\d.]+)\)$/.exec(c)?.[1] ?? 1);
	expect(alpha(await cardStyle(page, 'backgroundColor'))).toBeLessThan(1);

	await seedStyle(request, { cards: 'raised' });
	await page.goto('/');
	await expect.poll(() => cardStyle(page, 'backdropFilter')).toBe('none');
	expect(alpha(await cardStyle(page, 'backgroundColor'))).toBe(1);
});

test('section and card titles follow the text tokens', async ({ page, request }) => {
	await seedStyle(request, {}, ':root { --text-lg: 30px; --text-md: 21px; }');
	await page.goto('/');
	const size = (sel: string) =>
		page
			.locator(sel)
			.first()
			.evaluate((el) => getComputedStyle(el).fontSize);
	await expect.poll(() => size('section h2')).toBe('30px');
	await expect.poll(() => size('.card-face.link .label')).toBe('21px');
});

const bodyImage = (page: Page) =>
	page.locator('body').evaluate((el) => getComputedStyle(el).backgroundImage);

for (const word of ['aurora', 'dots']) {
	test(`the ${word} background is made of gradients that follow the theme`, async ({
		page,
		request
	}) => {
		const seedWord = async (accent: string, bg: string) => {
			const doc = JSON.parse(fixture('config.json')) as Record<string, unknown>;
			doc.settings = {
				theme: { mode: 'light', light: { accent, bg }, style: { background: word } }
			};
			await seed(request, JSON.stringify(doc));
			await page.goto('/');
		};
		await seedWord('#ff0000', '#101010');
		await expect.poll(() => bodyImage(page)).toContain('gradient');
		const red = await bodyImage(page);
		expect(red).not.toContain('url(');
		const redBg = await bodyBg(page);
		await seedWord('#00ff00', '#202020');
		await expect.poll(() => bodyImage(page)).not.toBe(red);
		expect(await bodyBg(page)).not.toBe(redBg);
		expect(await bodyImage(page)).not.toContain('url(');
	});
}

test('the theme dialog offers the new words', async ({ page, request }) => {
	await seedTheme(request);
	await page.goto('/');
	await editButton(page).click();
	await page
		.getByRole('toolbar', { name: 'Edit mode' })
		.getByRole('button', { name: 'Theme' })
		.click();
	const style = page.getByRole('dialog', { name: 'Theme' }).getByRole('group', { name: 'Style' });
	await expect(style.getByLabel('Cards').getByRole('option', { name: 'Glass' })).toHaveCount(1);
	await expect(style.getByLabel('Background').getByRole('option', { name: 'Aurora' })).toHaveCount(
		1
	);
	await expect(style.getByLabel('Background').getByRole('option', { name: 'Dots' })).toHaveCount(1);
});

test('a glass link card stays translucent on hover', async ({ page, request }) => {
	await seedStyle(request, { cards: 'glass' });
	await page.goto('/');
	const link = page.locator('a.card-face').first();
	await link.hover();
	await expect
		.poll(() => link.evaluate((el) => getComputedStyle(el).backgroundColor))
		.toMatch(/\//);
	const alpha = await link.evaluate((el) => getComputedStyle(el).backgroundColor);
	expect(Number(/\/\s*([\d.]+)\)$/.exec(alpha)?.[1] ?? 1)).toBeLessThan(1);
});
