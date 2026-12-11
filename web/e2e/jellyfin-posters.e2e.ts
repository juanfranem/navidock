import type { Page, Route } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The covers of M12a (ADR 0064) with the APIs intercepted: /api/values and
// the image route answer canned data, so no Jellyfin is involved and nothing
// leaves the machine. Real Jellyfin requests are covered by the Go tests.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A 1×1 PNG.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
	'base64'
);
const T1 = 'a1b2c3d4e5f60718293a4b5c6d7e8f90';
const T2 = '11111111111111111111111111111111';
const T3 = '0123456789abcdef0123456789abcdef';
const ALBUM = 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const BAD = 'cccccccccccccccccccccccccccccccc';

const posters = (withImages: boolean) => ({
	items: [
		{ title: 'The Lantern Keeper', subtitle: '2025', shape: 'poster', image: T1 },
		{ title: 'Harbor Lights', subtitle: 'S02E05 · The Fog Bell', shape: 'poster', image: T2 },
		{ title: 'Night Ferry', subtitle: '2019', shape: 'poster', image: T3 },
		{ title: 'Quiet Tides', subtitle: 'The Paper Moons', shape: 'square', image: ALBUM },
		{ title: 'Lantern Collection', shape: 'poster' }
	].map((it) => {
		const { image, ...rest } = it;
		return withImages && image ? { ...rest, image: `card-image:${image}` } : rest;
	})
});

const playing = (withImages: boolean) => ({
	items: [
		{
			title: 'Harbor Lights · S02E05',
			subtitle: 'Android TV',
			progress: 42,
			state: 'active',
			...(withImages && { image: `card-image:${T2}`, shape: 'poster' })
		},
		{
			title: 'Low Tide',
			subtitle: 'Finamp',
			progress: 41,
			state: 'active',
			...(withImages && { image: `card-image:${ALBUM}`, shape: 'square' })
		},
		{ title: 'Harbor News 24', subtitle: 'Jellyfin Web', state: 'active' }
	]
});

let guest = false;
let imageRequests: string[] = [];

test.beforeEach(async ({ request, page }) => {
	guest = false;
	imageRequests = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'k1', integration: 'jellyfin', name: 'Media', options: { url: 'http://127.0.0.1:9' } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sMedia',
							title: 'Media',
							span: 4,
							cards: [
								{
									id: 'cPosters',
									type: 'jellyfin.latest-posters',
									w: 4,
									h: 2,
									options: { connection: 'k1' }
								},
								{
									id: 'cPlaying',
									type: 'jellyfin.now-playing',
									w: 2,
									h: 2,
									options: { connection: 'k1' }
								}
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
			cPosters: posters(!guest),
			cPlaying: playing(!guest)
		};
		const body = Object.fromEntries(
			cards
				.filter((id) => id in data)
				.map((id) => [
					id,
					{
						value: { data: data[id] },
						fetchedAt: new Date().toISOString(),
						stale: false,
						error: null
					}
				])
		);
		return route.fulfill({ json: body });
	});
	await page.route('**/api/cards/*/image**', (route: Route) => {
		const target = new URL(route.request().url()).searchParams.get('target') ?? '';
		imageRequests.push(target);
		if (target === BAD) return route.fulfill({ status: 502, body: '' });
		return route.fulfill({ status: 200, contentType: 'image/png', body: PNG });
	});
});

const grid = (page: Page) => page.locator('[data-view="posters"]');

test('a posters card shows its covers, a square album and a placeholder', async ({ page }) => {
	await page.goto('/');
	const view = grid(page);
	await expect(view.getByRole('heading')).toHaveText('Jellyfin: recently added (covers)');
	await expect(view.getByRole('listitem')).toHaveCount(5);
	const covers = view.locator('img:not(.card-header img)');
	await expect(covers).toHaveCount(4);
	// Every cover loads from the card's own route and decodes.
	await expect
		.poll(() =>
			covers.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);
	for (const img of await covers.all()) {
		await expect(img).toHaveAttribute(
			'src',
			/^\/api\/cards\/cPosters\/image\?target=[0-9a-f]{32}$/
		);
		await expect(img).toHaveAttribute('alt', '');
		await expect(img).toHaveAttribute('loading', 'lazy');
		await expect(img).toHaveAttribute('decoding', 'async');
	}
	// Posters are 2:3, the album is square.
	const box = async (name: string) =>
		(await view.getByRole('listitem').filter({ hasText: name }).locator('.cover').boundingBox())!;
	const poster = await box('The Lantern Keeper');
	expect(poster.height / poster.width).toBeCloseTo(1.5, 1);
	const album = await box('Quiet Tides');
	expect(album.height / album.width).toBeCloseTo(1, 1);
	// An item without artwork keeps its tile and shows its title in the box.
	const bare = view.getByRole('listitem').filter({ hasText: 'Lantern Collection' });
	await expect(bare.locator('img')).toHaveCount(0);
	await expect(bare.locator('.placeholder')).toHaveText('Lantern Collection');
	const bareBox = (await bare.locator('.cover').boundingBox())!;
	expect(bareBox.width).toBeCloseTo(poster.width, 0);
	expect(bareBox.height).toBeCloseTo(poster.height, 0);
	await expect(view).toContainText('S02E05 · The Fog Bell');
	// The now playing card on the board asks for two of the same covers.
	expect([...new Set(imageRequests)].sort()).toEqual([ALBUM, T1, T2, T3].sort());
});

test('a cover that fails is requested once more, then the title is shown', async ({ page }) => {
	await page.clock.install();
	await page.route('**/api/values**', (route) =>
		route.fulfill({
			json: {
				cPosters: {
					value: {
						data: {
							items: [
								{ title: 'Broken Cover', shape: 'poster', image: `card-image:${BAD}` },
								{ title: 'Fine Cover', shape: 'poster', image: `card-image:${T1}` }
							]
						}
					},
					fetchedAt: new Date().toISOString(),
					stale: false,
					error: null
				}
			}
		})
	);
	await page.goto('/');
	const tile = grid(page).getByRole('listitem').filter({ hasText: 'Broken Cover' });
	await expect(tile).toBeVisible();
	await expect.poll(() => imageRequests.filter((t) => t === BAD).length).toBe(1);
	await expect(tile.locator('.placeholder')).toHaveText('Broken Cover');
	await page.clock.runFor(2100);
	await expect.poll(() => imageRequests.filter((t) => t === BAD).length).toBe(2);
	await page.clock.runFor(10_000);
	await expect(tile.locator('.placeholder')).toHaveText('Broken Cover');
	expect(imageRequests.filter((t) => t === BAD)).toHaveLength(2);
	// The other cover is untouched.
	await expect(
		grid(page).getByRole('listitem').filter({ hasText: 'Fine Cover' }).locator('img')
	).toHaveCount(1);
	// Never retried: the tile asks once, and the card's blurred backdrop (M22i)
	// may ask for the same cover again when the browser does not reuse the image.
	expect(imageRequests.filter((t) => t === T1).length).toBeLessThanOrEqual(2);
});

test('two tiles sharing a failing cover do not ask for it forever', async ({ page }) => {
	await page.clock.install();
	await page.route('**/api/values**', (route) =>
		route.fulfill({
			json: {
				cPosters: {
					value: {
						data: {
							items: [
								{ title: 'Twin One', shape: 'poster', image: `card-image:${BAD}` },
								{ title: 'Twin Two', shape: 'poster', image: `card-image:${BAD}` }
							]
						}
					},
					fetchedAt: new Date().toISOString(),
					stale: false,
					error: null
				}
			}
		})
	);
	await page.goto('/');
	const view = grid(page);
	await expect(view.getByRole('listitem')).toHaveCount(2);
	await expect.poll(() => imageRequests.filter((t) => t === BAD).length).toBeGreaterThan(0);
	await page.clock.runFor(2100);
	await page.clock.runFor(10_000);
	await expect(view.locator('.placeholder')).toHaveCount(2);
	// One round for the first try and one for the retry, one request per tile at most.
	const settled = imageRequests.filter((t) => t === BAD).length;
	expect(settled).toBeLessThanOrEqual(4);
	await page.clock.runFor(60_000);
	expect(imageRequests.filter((t) => t === BAD)).toHaveLength(settled);
});

test('a guest gets placeholders and the page never asks for an image', async ({ page }) => {
	guest = true; // the server strips the references while login is on (ADR 0064)
	await page.goto('/');
	const view = grid(page);
	await expect(view.getByRole('listitem')).toHaveCount(5);
	await expect(view.locator('img:not(.card-header img)')).toHaveCount(0);
	await expect(view.locator('.placeholder')).toHaveCount(5);
	await expect(view).toContainText('The Lantern Keeper');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(page.locator('[data-view="progress"] img:not(.card-header img)')).toHaveCount(0);
	expect(imageRequests).toEqual([]);
});

test('now playing shows a cover beside each stream that has one', async ({ page }) => {
	await page.goto('/');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.locator('img')).toHaveCount(2);
	await expect
		.poll(() =>
			rows
				.locator('img')
				.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);
	await expect(rows.filter({ hasText: 'Harbor News 24' }).locator('img')).toHaveCount(0);
	const poster = (await rows.filter({ hasText: 'Harbor Lights' }).locator('img').boundingBox())!;
	expect(poster.width).toBeCloseTo(40, 0);
	expect(poster.height).toBeCloseTo(60, 0);
	const album = (await rows.filter({ hasText: 'Low Tide' }).locator('img').boundingBox())!;
	expect(album.height).toBeCloseTo(40, 0);
	// The text and the bar are still there.
	await expect(rows.first().getByRole('progressbar')).toHaveAttribute('value', '42');
});
