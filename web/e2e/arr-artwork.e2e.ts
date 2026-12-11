import type { Route } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The *arr posters, wanted counts and disk space of M12b (ADR 0064) with the
// APIs intercepted: /api/values and the image route answer canned data, so no
// Sonarr, Radarr or Lidarr is involved and nothing leaves the machine. The
// real upstream requests are covered by the Go tests.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A 1×1 PNG.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
	'base64'
);

const queue = (withImages: boolean) => ({
	items: [
		{
			title: 'Harbor Lights · S02E05',
			subtitle: 'The Fog Bell',
			progress: 42,
			state: 'active',
			...(withImages && { image: 'card-image:series-1', shape: 'poster' })
		},
		{ title: 'Mystery.Release.720p', progress: 0, state: 'queued' }
	]
});

const calendar = (withImages: boolean) => ({
	items: [
		{
			title: 'Paper Planets',
			source: 'S03E04 · Orbit',
			time: '2026-12-10T02:00:00Z',
			...(withImages && { image: 'card-image:series-5', shape: 'poster' })
		}
	]
});

const albums = (withImages: boolean) => ({
	items: [
		{
			title: 'Harbor Songs II',
			source: 'The Lanterns',
			time: '2026-12-11T00:00:00Z',
			...(withImages && { image: 'card-image:album-13', shape: 'square' })
		}
	]
});

const wanted = {
	items: [
		{ labelKey: 'missing', value: 1234 },
		{ labelKey: 'cutoffUnmet', value: 56 }
	]
};

const GIB = 2 ** 30;
const disk = {
	items: [
		{ name: '/data/tv', state: 'ok', usage: { used: 450 * GIB, total: 1000 * GIB } },
		{ name: '/data/anime', state: 'warning', usage: { used: 950 * GIB, total: 1000 * GIB } }
	]
};

let guest = false;
let imageRequests: string[] = [];

test.beforeEach(async ({ request, page }) => {
	guest = false;
	imageRequests = [];
	const card = (id: string, type: string, connection: string, w = 2, h = 2) => ({
		id,
		type,
		w,
		h,
		options: { connection }
	});
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'k1', integration: 'sonarr', name: 'Shows', options: { url: 'http://127.0.0.1:9' } },
				{ id: 'k2', integration: 'lidarr', name: 'Music', options: { url: 'http://127.0.0.1:9' } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sArr',
							title: 'Media',
							span: 4,
							cards: [
								card('cQueue', 'sonarr.queue', 'k1', 4),
								card('cCal', 'sonarr.calendar', 'k1', 4),
								card('cAlbums', 'lidarr.calendar', 'k2', 4),
								card('cWanted', 'sonarr.wanted', 'k1'),
								card('cDisk', 'sonarr.disk', 'k1')
							]
						}
					]
				}
			]
		})
	);
	await page.route('**/api/values**', (route: Route) => {
		const cards = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const data: Record<string, unknown> = {
			cQueue: queue(!guest),
			cCal: calendar(!guest),
			cAlbums: albums(!guest),
			cWanted: wanted,
			cDisk: disk
		};
		const body = Object.fromEntries(
			cards
				.filter((id) => id in data)
				.map((id) => [
					id,
					{
						value: {
							data: data[id],
							...(id === 'cWanted' && { stat: { value: '1234' } })
						},
						fetchedAt: new Date().toISOString(),
						stale: false,
						error: null
					}
				])
		);
		return route.fulfill({ json: body });
	});
	await page.route('**/api/cards/*/image**', (route: Route) => {
		imageRequests.push(new URL(route.request().url()).searchParams.get('target') ?? '');
		return route.fulfill({ status: 200, contentType: 'image/png', body: PNG });
	});
});

const view = (page: import('@playwright/test').Page, type: string) =>
	page.locator(`[data-view="${type}"]`);

test('a queue and a calendar show posters, an album shows a square cover', async ({ page }) => {
	await page.goto('/');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows).toHaveCount(2);
	const cover = rows.filter({ hasText: 'Harbor Lights' }).locator('img');
	await expect(cover).toHaveAttribute('src', /^\/api\/cards\/cQueue\/image\?target=series-1$/);
	await expect(rows.filter({ hasText: 'Mystery.Release' }).locator('img')).toHaveCount(0);

	const lists = page.locator('[data-view="list"]');
	await expect(lists).toHaveCount(2);
	const poster = lists.first().locator('img.thumb.poster');
	await expect(poster).toHaveCount(1);
	await expect(poster).toHaveAttribute('src', /target=series-5$/);
	const square = lists.nth(1).locator('img.thumb.square');
	await expect(square).toHaveCount(1);
	await expect(square).toHaveAttribute('src', /^\/api\/cards\/cAlbums\/image\?target=album-13$/);

	// Covers load lazily, so bring each into view first.
	const covers = page.locator('img.thumb, [data-view="progress"] img:not(.card-header img)');
	await expect(covers).toHaveCount(3);
	for (const img of await covers.all()) await img.scrollIntoViewIfNeeded();
	await expect
		.poll(() =>
			covers.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);
	// 2:3 and 1:1, 2.5 rem wide.
	const p = (await poster.boundingBox())!;
	expect(p.width).toBeCloseTo(40, 0);
	expect(p.height).toBeCloseTo(60, 0);
	const s = (await square.boundingBox())!;
	expect(s.width).toBeCloseTo(40, 0);
	expect(s.height).toBeCloseTo(40, 0);
	expect([...new Set(imageRequests)].sort()).toEqual(['album-13', 'series-1', 'series-5']);
});

test('a wanted card shows two localised numbers', async ({ page }) => {
	await page.goto('/');
	const counts = view(page, 'counts');
	await expect(counts.getByRole('heading')).toHaveText('Sonarr: wanted');
	const dl = counts.locator('dl');
	await expect(dl.locator('dt')).toHaveText(['Missing', 'Cutoff unmet']);
	await expect(dl.locator('dd')).toHaveText(['1,234', '56']);
});

test('a disk card shows usage bars and a warning row', async ({ page }) => {
	await page.goto('/');
	const status = view(page, 'status');
	await expect(status.getByRole('heading')).toHaveText('Sonarr: disk space');
	const meters = status.getByRole('meter');
	await expect(meters).toHaveCount(2);
	await expect(meters.first()).toHaveAttribute('aria-valuenow', '45');
	await expect(meters.nth(1)).toHaveAttribute('aria-valuenow', '95');
	await expect(status.locator('.state[data-state="warning"]')).toHaveCount(1);
	await expect(status).toContainText('/data/anime');
});

test('a guest gets rows without covers and no image request', async ({ page }) => {
	guest = true; // the server strips the references while login is on (ADR 0064)
	await page.goto('/');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows).toHaveCount(2);
	await expect(rows.first()).toContainText('Harbor Lights');
	await expect(page.locator('[data-view="list"]')).toHaveCount(2);
	await expect(page.locator('[data-view="list"]').first()).toContainText('Paper Planets');
	await expect(page.locator('[data-view] img:not(.card-header img)')).toHaveCount(0);
	expect(imageRequests).toEqual([]);
});
