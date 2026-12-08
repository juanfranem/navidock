import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Locator } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Jellyfin "libraries" card against the real server (M5c): the Jellyfin
// API is served by a local server this file starts, never the network. It
// answers only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '0f1e2d3c4b5a69788796a5b4c3d2e1f0';
const testdata = path.join(import.meta.dirname, '../../internal/integration/jellyfin/testdata');
const folders = readFileSync(path.join(testdata, 'media-folders.json'));
const info = readFileSync(path.join(testdata, 'system-info.json'));
const counts: Record<string, number> = {
	aa11aa11aa11aa11aa11aa11aa11aa11: 1_234_567,
	bb22bb22bb22bb22bb22bb22bb22bb22: 12345,
	'3f2504e0-4f89-11d3-9a0c-0305e82c3301': 1500,
	dd44dd44dd44dd44dd44dd44dd44dd44: 87,
	EE55EE55EE55EE55EE55EE55EE55EE55: 0
};

let jellyfin: http.Server;
let base: string;
let seen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	jellyfin = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, auth: req.headers.authorization });
		if (req.headers.authorization !== `MediaBrowser Token="${KEY}"`) {
			res.writeHead(401).end();
			return;
		}
		const parent = url.searchParams.get('parentId') ?? '';
		const body =
			url.pathname === '/media/Library/MediaFolders'
				? folders
				: url.pathname === '/media/System/Info'
					? info
					: url.pathname === '/media/Items' && Object.hasOwn(counts, parent)
						? JSON.stringify({ Items: [], TotalRecordCount: counts[parent], StartIndex: 0 })
						: undefined;
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => jellyfin.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(jellyfin.address() as AddressInfo).port}/media`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => jellyfin.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sMedia', title: 'Media', span: 2, cards: [] }]
				}
			]
		})
	);
});

/** Whether anything in the view is wider than its box. */
const overflows = (view: Locator) =>
	view.evaluate((el) =>
		[el, ...el.querySelectorAll('dl, dl > div, dt, dd')].some(
			(e) => e.scrollWidth > e.clientWidth + 1
		)
	);

test('a Jellyfin libraries card: counts in the user locale', async ({ page, browser }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Jellyfin server' });
	await form.getByLabel('Name', { exact: true }).fill('Living room');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Jellyfin: libraries' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Jellyfin: libraries' });
	await expect(card).toContainText('each library of the whole server');
	await card.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const view = page.locator('[data-view="counts"]');
	await expect(view.getByRole('heading')).toHaveText('Jellyfin: libraries');
	await expect(view.getByRole('term')).toHaveText([
		'Movies',
		'Shows',
		'Música',
		'Home & family',
		'Audiobooks'
	]);
	await expect(view.getByRole('definition')).toHaveText([
		/^1\.2M\s*1,234,567$/,
		'12,345',
		'1,500',
		'87',
		'0'
	]);
	// A big number is shown short, read in full and shown in full as a tooltip.
	const big = view.getByRole('definition').first();
	await expect(big.locator('[aria-hidden="true"]')).toHaveText('1.2M');
	await expect(big.locator('.sr-only')).toHaveText('1,234,567');
	await expect(big.getByTitle('1,234,567')).toBeVisible();
	// At the default size nothing is wider than the card.
	expect(await overflows(view)).toBe(false);
	// A narrow card lists one library per row; the rest scroll into view.
	await expect(view.getByRole('definition').nth(3)).toBeInViewport();
	await view.getByRole('definition').last().scrollIntoViewIfNeeded();
	await expect(view.getByRole('definition').last()).toBeInViewport();
	// The scrolling list is a named region reachable by keyboard.
	const region = view.getByRole('region', { name: 'Jellyfin: libraries: all numbers' });
	await region.focus();
	await expect(region).toBeFocused();

	expect(seen.filter((r) => r.path === '/media/Items').length).toBe(5);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: `MediaBrowser Token="${KEY}"` });
	}

	// A wide card shows a grid of large numbers, still within the card.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: libraries' }).click();
	const edit = page.getByRole('dialog', { name: 'Edit card: Jellyfin: libraries' });
	await edit.getByLabel('Width').selectOption('4');
	await edit.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	const cells = view.locator('dl > div');
	await expect(cells).toHaveCount(5);
	const [first, second] = await Promise.all([
		cells.nth(0).boundingBox(),
		cells.nth(1).boundingBox()
	]);
	expect(second!.y).toBe(first!.y); // side by side
	expect(await overflows(view)).toBe(false);

	// The same board in a Spanish browser: Spanish title and number format.
	const context = await browser.newContext({ locale: 'es-ES' });
	const es = await context.newPage();
	await es.setViewportSize({ width: 1440, height: 900 });
	await es.goto('/');
	const esView = es.locator('[data-view="counts"]');
	await expect(esView.getByRole('heading')).toHaveText('Jellyfin: bibliotecas');
	await expect(esView.getByRole('definition')).toHaveText([
		/^1,2\sM\s*1\.234\.567$/,
		'12.345',
		'1500',
		'87',
		'0'
	]);
	expect(await overflows(esView)).toBe(false);
	await context.close();

	// A one-row cell shows the first library, its number read in full too.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: libraries' }).click();
	await edit.getByLabel('Height').selectOption('1');
	await edit.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	const row = view.locator('.row-text');
	await expect(row).toContainText('Movies');
	await expect(row.locator('[aria-hidden="true"]')).toHaveText('1.2M');
	await expect(row.locator('.sr-only')).toHaveText('1,234,567');
	await expect(row.getByTitle('1,234,567')).toBeVisible();
	await expect(view.locator('.row-title')).toHaveAttribute('title', 'Jellyfin: libraries');

	// At 1×1 the number is never cut: the label gives way, with a tooltip.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: libraries' }).click();
	await edit.getByLabel('Width').selectOption('1');
	await edit.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	await expect(row.locator('.count-label')).toHaveAttribute('title', 'Movies');
	const [cardBox, numberBox] = await Promise.all([
		view.boundingBox(),
		row.locator('.count-number').boundingBox()
	]);
	expect(numberBox!.x).toBeGreaterThanOrEqual(cardBox!.x);
	expect(numberBox!.x + numberBox!.width).toBeLessThanOrEqual(cardBox!.x + cardBox!.width);
	expect(
		await row
			.locator('.count-number')
			.evaluate((el) => el.scrollWidth <= el.clientWidth + 1 && el.clientWidth > 0)
	).toBe(true);
});
