import type { APIRequestContext, Locator, Page } from '@playwright/test';
import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

interface Doc {
	boards: {
		sections: {
			title: string;
			layout?: string;
			cards: { w: number; h: number; variant?: string; options: { label: string } }[];
		}[];
	}[];
}

/** Seeds the fixture after `change` edits it (Media: Jellyfin, Sonarr, radarr). */
async function seedWith(request: APIRequestContext, change: (d: Doc) => void = () => {}) {
	const doc = JSON.parse(fixture('config.json')) as Doc;
	change(doc);
	await seed(request, JSON.stringify(doc));
}

const media = (d: Doc) => d.boards[0].sections[0];
const serverDoc = async (request: APIRequestContext) =>
	(await (await request.get('/api/config')).json()) as Doc & { version: number };
const card = (page: Page, label: string) => page.getByTestId('card').filter({ hasText: label });
const box = async (l: Locator) => (await l.boundingBox())!;
const handle = (page: Page, label: string) =>
	page.getByRole('button', { name: `Move ${label}`, exact: true });

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

test('a tile card shows its icon above its centred label', async ({ page, request }) => {
	await seedWith(request, (d) => {
		media(d).cards[0].variant = 'tile'; // Jellyfin, one row high
		Object.assign(media(d).cards[1], { variant: 'tile', h: 2 }); // Sonarr
		media(d).cards[2].variant = 'tile'; // radarr, one column wide
	});
	await page.goto('/');
	const jelly = card(page, 'Jellyfin');
	await expect(jelly).toHaveAttribute('data-type', 'link');
	await expect(jelly).toHaveAttribute('data-variant', 'tile');
	await expect(card(page, 'Router')).toHaveAttribute('data-variant', 'compact');

	for (const tile of [jelly, card(page, 'Sonarr'), card(page, 'radarr')]) {
		const cell = await box(tile);
		const icon = await box(tile.locator('.icon'));
		const label = await box(tile.locator('.label'));
		expect(label.height).toBeGreaterThan(10);
		expect(icon.y + icon.height).toBeLessThanOrEqual(label.y);
		expect(Math.abs(icon.x + icon.width / 2 - (cell.x + cell.width / 2))).toBeLessThan(2);
		expect(Math.abs(label.x + label.width / 2 - (cell.x + cell.width / 2))).toBeLessThan(2);
		// Nothing is clipped, even in a one-row cell.
		expect(icon.y).toBeGreaterThanOrEqual(cell.y);
		expect(label.y + label.height).toBeLessThanOrEqual(cell.y + cell.height);
	}
	// Taller cells get the full-size icon (3rem).
	expect((await box(card(page, 'Sonarr').locator('.icon'))).height).toBe(48);
	expect((await box(jelly.locator('.icon'))).height).toBeLessThan(48);
});

test('a list section shows short full-width rows and keeps the grid sizes', async ({
	page,
	request
}) => {
	await seedWith(request, (d) => (media(d).layout = 'list'));
	await page.goto('/');
	const section = page.getByTestId('section').filter({ hasText: 'Media' });
	await expect(section).toHaveAttribute('data-layout', 'list');
	const rowH = await page.evaluate(() =>
		parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--row-h'))
	);
	const width = (await box(section)).width;
	for (const label of ['Jellyfin', 'Sonarr', 'radarr']) {
		const b = await box(card(page, label));
		expect(b.width).toBeGreaterThan(width - 2);
		expect(b.height).toBeLessThan(rowH * 16);
	}
	const [a, b] = [await box(card(page, 'Jellyfin')), await box(card(page, 'Sonarr'))];
	expect(b.y).toBeGreaterThan(a.y + a.height - 1);

	// Back to a grid: Jellyfin (w 2) is wider than radarr (w 1) again.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await section.getByRole('button', { name: 'Section settings' }).click();
	const dlg = page.getByRole('dialog', { name: 'Edit section' });
	await dlg.getByLabel('Layout').selectOption('grid');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await save(page);
	await expect(section).toHaveAttribute('data-layout', 'grid');
	expect((await box(card(page, 'Jellyfin'))).width).toBeGreaterThan(
		(await box(card(page, 'radarr'))).width * 1.5
	);
	expect(media(await serverDoc(request))).not.toHaveProperty('layout');
});

test('card style and section layout are set in the forms', async ({ page, request }) => {
	await seedWith(request);
	await startEditing(page);
	await card(page, 'Sonarr').getByRole('button', { name: 'Sonarr', exact: true }).click();
	let dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByRole('radiogroup', { name: 'Size' })).toBeVisible();
	await dlg.getByLabel('Style').selectOption('tile');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(card(page, 'Sonarr')).toHaveAttribute('data-variant', 'tile');

	const section = page.getByTestId('section').filter({ hasText: 'Media' });
	await section.getByRole('button', { name: 'Section settings' }).click();
	dlg = page.getByRole('dialog', { name: 'Edit section' });
	await dlg.getByLabel('Layout').selectOption('list');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(section).toHaveAttribute('data-layout', 'list');

	// Size fields have no effect in a list, so the form hides them.
	await card(page, 'Jellyfin').getByRole('button', { name: 'Jellyfin', exact: true }).click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Style')).toHaveValue('compact');
	await expect(dlg.getByRole('radiogroup', { name: 'Size' })).toHaveCount(0);
	await dlg.getByRole('button', { name: 'Cancel' }).click();

	await save(page);
	const doc = await serverDoc(request);
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(media(doc).layout).toBe('list');
	expect(media(doc).cards.map((c) => c.variant)).toEqual([undefined, 'tile', undefined]);
	expect(media(doc).cards[0]).toMatchObject({ w: 2, h: 1 });
});

test('cards reorder inside a list and keep their size when leaving it', async ({
	page,
	request
}) => {
	await seedWith(request, (d) => (media(d).layout = 'list'));
	await startEditing(page);

	// Pointer: radarr to the top half of Jellyfin.
	const from = await box(handle(page, 'radarr'));
	const to = await box(card(page, 'Jellyfin'));
	await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
	await page.mouse.down();
	await page.mouse.move(from.x + 10, from.y + 10, { steps: 2 });
	await page.mouse.move(to.x + to.width / 2, to.y + to.height * 0.2, { steps: 12 });
	await page.mouse.up();
	await expect(page.getByTestId('card')).toHaveText([/radarr/, /Jellyfin/, /Sonarr/, /Router/]);

	// Keyboard: Jellyfin down past Sonarr into Tools (a grid section).
	const live = page.getByTestId('live');
	await handle(page, 'Jellyfin').focus();
	await page.keyboard.press('Space');
	await page.keyboard.press('ArrowDown');
	await page.keyboard.press('ArrowDown');
	await expect(live).toHaveText('Jellyfin: position 1 of 2 in Tools.');
	await page.keyboard.press('Space');
	await save(page);

	const doc = await serverDoc(request);
	expect(doc.boards[0].sections.map((s) => s.cards.map((c) => c.options.label))).toEqual([
		['radarr', 'Sonarr'],
		['Jellyfin', 'Router']
	]);
	expect(doc.boards[0].sections[1].cards[0]).toMatchObject({ w: 2, h: 1 });
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the new fields are translated', async ({ page, request }) => {
		await seedWith(request);
		await page.goto('/');
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await card(page, 'Sonarr').getByRole('button', { name: 'Sonarr', exact: true }).click();
		const style = page.getByRole('dialog').getByLabel('Estilo');
		await expect(style.locator('option')).toHaveText(['Compacta', 'Mosaico']);
		await page.getByRole('dialog').getByRole('button', { name: 'Cancelar' }).click();
		await page.getByRole('button', { name: 'Ajustes de la sección' }).first().click();
		const layout = page.getByRole('dialog').getByLabel('Disposición');
		await expect(layout.locator('option')).toHaveText(['Cuadrícula', 'Lista']);
	});
});
