import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, openSettings, SCHEMA_VERSION, seed, test } from './helpers';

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

const saveButton = (page: Page) => page.getByRole('button', { name: 'Save', exact: true });

test('the appearance page previews, saves and cancels', async ({ page, request }) => {
	await seedTheme(request);
	await page.emulateMedia({ colorScheme: 'light' });

	// Cancel the edit mode: the saved theme is back.
	await openSettings(page, 'appearance');
	await page.getByRole('radio', { name: 'Dark' }).check();
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
	page.once('dialog', (d) => void d.accept()); // "discard changes?"
	await page.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);

	// Live preview, then Save persists it.
	await openSettings(page, 'appearance');
	await page
		.getByRole('group', { name: 'Light colours' })
		.getByLabel('Background', { exact: true })
		.fill('#ff0000');
	await expect.poll(() => bodyBg(page)).toBe(RED);
	await expect(
		page.getByRole('button', { name: 'Reset Background (Light colours) to the default' })
	).toBeEnabled();
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();

	const doc = (await (await request.get('/api/config')).json()) as {
		version: number;
		settings?: unknown;
	};
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(doc.settings).toEqual({ theme: { light: { bg: '#ff0000' } } });
	await page.reload();
	await expect.poll(() => bodyBg(page)).toBe(RED);

	// "Default" removes the colour, and an empty theme leaves the file.
	await page
		.getByRole('button', { name: 'Reset Background (Light colours) to the default' })
		.click();
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);
	// The reset button disables itself, so focus moves to its colour input.
	await expect(
		page.getByRole('group', { name: 'Light colours' }).getByLabel('Background', { exact: true })
	).toBeFocused();
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();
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

test('the appearance page previews and saves style options', async ({ page, request }) => {
	await seedTheme(request);
	await page.goto('/');
	await expect.poll(() => editStyle(page, 'borderRadius')).toBe('8px');
	await openSettings(page, 'appearance');
	const style = page.getByRole('group', { name: 'Style' });
	await style.getByLabel('Corners').selectOption({ label: 'Square' });
	await style.getByLabel('Cards').selectOption({ label: 'Raised' });
	await expect(page.locator('html')).toHaveAttribute('data-nd-corners', 'square');
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();
	let doc = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(doc.settings).toEqual({ theme: { style: { corners: 'square', cards: 'raised' } } });
	await page.reload();
	await expect(style.getByLabel('Corners')).toHaveValue('square');

	// Back to the defaults: nothing is left in the file.
	await style.getByLabel('Corners').selectOption({ label: 'Rounded' });
	await style.getByLabel('Cards').selectOption({ label: 'Flat' });
	await expect(page.locator('html')).not.toHaveAttribute('data-nd-corners');
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();
	doc = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(doc).not.toHaveProperty('settings');
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the appearance page is translated', async ({ page, request }) => {
		await seedTheme(request);
		await page.goto('/settings/appearance');
		const main = page.getByRole('main');
		await expect(main.getByRole('radio', { name: 'Automático (según el sistema)' })).toBeChecked();
		await expect(main.getByRole('group', { name: 'Colores oscuros' })).toBeVisible();
		await expect(main.getByRole('group', { name: 'Estilo' }).getByLabel('Esquinas')).toHaveValue(
			'rounded'
		);
		await expect(
			main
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

test('the appearance page offers the new words', async ({ page, request }) => {
	await seedTheme(request);
	await openSettings(page, 'appearance');
	const style = page.getByRole('group', { name: 'Style' });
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
