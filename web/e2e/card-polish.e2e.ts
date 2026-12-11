import type { Page, Route } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// Card polish (M22i, ADR 0089): the shared header, the big number, the cover
// backdrop and the empty and error states, with /api/values and the image
// route answering canned data (no service involved, nothing leaves the machine).

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A 1×1 PNG.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
	'base64'
);
const T1 = 'a1b2c3d4e5f60718293a4b5c6d7e8f90';
const T2 = '11111111111111111111111111111111';

const posters = (withImages: boolean) => ({
	items: [
		{ title: 'The Lantern Keeper', subtitle: '2025', shape: 'poster', image: T1 },
		{ title: 'Harbor Lights', subtitle: '2024', shape: 'poster', image: T2 }
	].map(({ image, ...rest }) => (withImages ? { ...rest, image: `card-image:${image}` } : rest))
});

const one = { items: [{ labelKey: 'missing', value: 1234567890123 }] };
const err = { code: 'upstream', status: 502, at: new Date().toISOString() };

type Entry = { data?: unknown; stat?: unknown; error?: typeof err; stale?: boolean };
let entries: Record<string, Entry> = {};
let imageRequests: string[] = [];

const cardOf = (id: string, type: string, w = 2, h = 2) => ({
	id,
	type,
	w,
	h,
	options: { connection: 'k1' }
});

async function setup(page: Page, request: Parameters<typeof seed>[0], css?: string) {
	const doc: Record<string, unknown> = {
		version: SCHEMA_VERSION,
		connections: [
			{ id: 'k1', integration: 'jellyfin', name: 'Media', options: { url: 'http://127.0.0.1:9' } },
			{ id: 'k2', integration: 'sonarr', name: 'Sonarr', options: { url: 'http://127.0.0.1:9' } }
		],
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 's1',
						title: 'Media',
						span: 4,
						cards: [
							cardOf('cPosters', 'jellyfin.latest-posters', 4, 2),
							{ ...cardOf('cOne', 'sonarr.wanted', 1, 2), options: { connection: 'k2' } },
							{
								...cardOf('cStat', 'sonarr.wanted', 1, 1),
								variant: 'stat',
								options: { connection: 'k2' }
							},
							cardOf('cEmpty', 'jellyfin.latest-posters', 2, 2),
							cardOf('cFail', 'jellyfin.latest-posters', 2, 2),
							cardOf('cOld', 'jellyfin.latest-posters', 2, 2)
						]
					}
				]
			}
		]
	};
	if (css !== undefined) doc.settings = { customCss: css };
	await seed(request, JSON.stringify(doc));
	await page.route('**/api/values**', (route: Route) => {
		const cards = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const body = Object.fromEntries(
			cards
				.filter((id) => id in entries)
				.map((id) => {
					const e = entries[id];
					return [
						id,
						{
							value:
								e.data === undefined ? null : { data: e.data, ...(e.stat ? { stat: e.stat } : {}) },
							fetchedAt: new Date().toISOString(),
							stale: e.stale ?? false,
							error: e.error ?? null
						}
					];
				})
		);
		return route.fulfill({ json: body });
	});
	await page.route('**/api/cards/*/image**', (route: Route) => {
		imageRequests.push(new URL(route.request().url()).searchParams.get('target') ?? '');
		// The real route answers no-store (internal/server/images.go): the backdrop must not fetch again.
		return route.fulfill({
			status: 200,
			contentType: 'image/png',
			headers: { 'Cache-Control': 'no-store' },
			body: PNG
		});
	});
}

test.beforeEach(() => {
	imageRequests = [];
	entries = {
		cPosters: { data: posters(true) },
		cOne: { data: one },
		cStat: {
			data: one,
			stat: { value: '12345678901234', unit: 'GB', label: 'Missing' }
		},
		cEmpty: { data: { items: [] } },
		cFail: { error: { ...err, code: 'missing_secret' } },
		cOld: { data: posters(false), error: err, stale: true }
	};
});

const card = (page: Page, id: string) => page.locator(`[data-card-id="${id}"]`);
const art = (page: Page, id: string) =>
	card(page, id).evaluate((el) => getComputedStyle(el, '::before').backgroundImage);

test('every card has a header with a logo, its title and a status dot', async ({
	page,
	request
}) => {
	await setup(page, request);
	await page.goto('/');
	const posterCard = card(page, 'cPosters');
	const header = posterCard.getByTestId('card-header');
	await expect(header.locator('.tile')).toHaveCount(1);
	await expect(header.getByRole('heading')).toHaveText('Jellyfin: recently added (covers)');
	const dot = header.getByTestId('card-status');
	await expect(dot).toHaveAttribute('data-status', 'ok');
	await expect(dot).toHaveAccessibleName('Up to date');
	// An error without a value, and an old value under an error.
	await expect(card(page, 'cFail').getByTestId('card-status')).toHaveAttribute(
		'data-status',
		'error'
	);
	await expect(card(page, 'cFail').getByTestId('card-status')).toHaveAccessibleName(
		'Could not be updated'
	);
	await expect(card(page, 'cOld').getByTestId('card-status')).toHaveAttribute(
		'data-status',
		'stale'
	);
	await expect(card(page, 'cOne').getByTestId('card-header')).toHaveCount(1);
	// A stat tile one unit high keeps only the dot.
	await expect(card(page, 'cStat').getByTestId('card-status')).toHaveAttribute('data-status', 'ok');
});

test('a card with no items and a failed card show the shared states', async ({ page, request }) => {
	await setup(page, request);
	await page.goto('/');
	const empty = card(page, 'cEmpty').locator('.state.empty');
	await expect(empty).toHaveText('Nothing to show yet');
	await expect(empty.locator('svg')).toHaveCount(1);
	const failed = card(page, 'cFail').getByTestId('integration-error');
	await expect(failed.locator('svg')).toHaveCount(1);
	await expect(failed).toHaveAttribute('role', 'status');
	await expect(failed).toContainText('Key missing');
});

test('one figure is large and fits a narrow card', async ({ page, request }) => {
	await setup(page, request);
	await page.goto('/');
	const value = card(page, 'cOne').locator('dd.value');
	await expect(value).toBeVisible();
	const size = await value.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
	// --text-2xl is 2rem; a narrow card shrinks it, but it stays large.
	expect(size).toBeGreaterThanOrEqual(18);
	expect(await value.evaluate((el) => getComputedStyle(el).fontWeight)).toBe('600');
	// Not cut: the whole figure fits its box.
	const box = (await card(page, 'cOne').boundingBox())!;
	expect(box.width).toBeLessThan(260);
	const inner = (await value.boundingBox())!;
	expect(inner.x + inner.width).toBeLessThanOrEqual(box.x + box.width + 1);
	expect(inner.y + inner.height).toBeLessThanOrEqual(box.y + box.height + 1);
});

test('a long number in a 1×1 stat tile is readable and does not overflow', async ({
	page,
	request
}) => {
	await setup(page, request);
	await page.goto('/');
	const tile = card(page, 'cStat');
	const value = tile.locator('.stat .value');
	await expect(value).toBeVisible();
	const size = await value.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
	expect(size).toBeLessThanOrEqual(32);
	expect(size).toBeGreaterThanOrEqual(10);
	// No ellipsis: the whole figure is laid out inside its box (it wraps).
	expect(await value.evaluate((el) => getComputedStyle(el).textOverflow)).not.toBe('ellipsis');
	expect(await value.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
	await expect(value).toHaveText('12345678901234');
	const box = (await tile.boundingBox())!;
	for (const part of [value, tile.locator('.stat .unit'), tile.locator('.stat .label')]) {
		const b = (await part.boundingBox())!;
		expect(b.x).toBeGreaterThanOrEqual(box.x - 1);
		expect(b.x + b.width).toBeLessThanOrEqual(box.x + box.width + 1);
		expect(b.y + b.height).toBeLessThanOrEqual(box.y + box.height + 1);
	}
});

test('custom CSS can resize the big number', async ({ page, request }) => {
	await setup(page, request, '.value { font-size: 13px; }');
	await page.goto('/');
	const value = card(page, 'cStat').locator('.stat .value');
	await expect.poll(() => value.evaluate((el) => getComputedStyle(el).fontSize)).toBe('13px');
});

test('the dashboard asks only for its own app, API and bundled assets', async ({
	page,
	request
}) => {
	await setup(page, request);
	const seen: string[] = [];
	page.on('request', (r) => seen.push(r.url()));
	await page.goto('/');
	await expect(card(page, 'cPosters').getByTestId('card-header')).toBeVisible();
	await page.waitForLoadState('networkidle');
	const origin = new URL(page.url()).origin;
	const allowed = [
		/^\/$/,
		/^\/_app\//, // the app and its bundled assets, logos included
		/^\/api\// // config, session, values and the card image route
	];
	const stray = seen.filter((u) => {
		if (u.startsWith('data:') || u.startsWith('blob:')) return false;
		const url = new URL(u);
		return url.origin !== origin || !allowed.some((re) => re.test(url.pathname));
	});
	expect(stray).toEqual([]);
	expect(seen.some((u) => u.includes('/_app/'))).toBe(true);
});

test('a card with covers has a backdrop from its first cover, with no URL of its own', async ({
	page,
	request
}) => {
	await setup(page, request);
	const urls: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/image')) urls.push(new URL(r.url()).search);
	});
	await page.goto('/');
	await expect(card(page, 'cPosters')).toHaveClass(/has-art/);
	await expect
		.poll(() => art(page, 'cPosters'))
		.toContain(`/api/cards/cPosters/image?target=${T1}`);
	// A card without covers has none.
	await expect(card(page, 'cOld')).not.toHaveClass(/has-art/);
	expect(await art(page, 'cOld')).toBe('none');
	// The backdrop reuses the cover's own URL: no other image is asked for.
	// Whether the browser fetches that URL once or twice is its cache's choice.
	await expect.poll(() => new Set(imageRequests).size).toBe(2);
	await page.waitForLoadState('networkidle');
	expect(imageRequests.filter((t) => t === T1).length).toBeLessThanOrEqual(2);
	expect(urls.every((u) => u.startsWith('?target='))).toBe(true);
});

test('a guest gets no backdrop and no image request', async ({ page, request }) => {
	entries.cPosters = { data: posters(false) };
	await setup(page, request);
	await page.goto('/');
	await expect(card(page, 'cPosters').getByTestId('card-header')).toBeVisible();
	await expect(card(page, 'cPosters')).not.toHaveClass(/has-art/);
	expect(imageRequests).toEqual([]);
});

test('custom CSS can drop the backdrop', async ({ page, request }) => {
	await setup(page, request, '.card-face { --card-art: none; }');
	await page.goto('/');
	await expect(card(page, 'cPosters')).toHaveClass(/has-art/);
	await expect.poll(() => art(page, 'cPosters')).toBe('none');
});

test('custom CSS can restyle the header', async ({ page, request }) => {
	await setup(page, request, '.card-header .title { font-size: 31px; }');
	await page.goto('/');
	const title = card(page, 'cPosters').locator('.card-header .title');
	await expect.poll(() => title.evaluate((el) => getComputedStyle(el).fontSize)).toBe('31px');
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });
	test('the status dot and the empty state are translated', async ({ page, request }) => {
		await setup(page, request);
		await page.goto('/');
		await expect(card(page, 'cPosters').getByTestId('card-status')).toHaveAccessibleName(
			'Actualizado'
		);
		await expect(card(page, 'cEmpty').locator('.state.empty')).toHaveText(
			'Aún no hay nada que mostrar'
		);
	});
});
