import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Frigate integration (M6c) against the real server and a local
// Frigate this file starts, never the network. It answers GET /api/events
// with events of the last hours, like Frigate's port 5000 (no login), and
// records every request so the test can check the query and that no
// Authorization header was sent.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// The e2e data dir may already hold this user (auth.e2e.ts uses the same).
const USER = 'admin';
const PASSWORD = 'password1';

let frigate: http.Server;
let base: string;
let seen: { method: string; path: string; query: URLSearchParams; auth: string | undefined }[] = [];

/** Three events, newest first, the way Frigate's EventResponse has them. */
function events() {
	const now = Date.now() / 1000;
	const event = (id: string, label: string, camera: string, zones: string[], ago: number) => ({
		id: `${now - ago}-${id}`,
		label,
		sub_label: null,
		camera,
		start_time: now - ago,
		end_time: now - ago + 20,
		false_positive: false,
		zones,
		thumbnail: null,
		has_clip: true,
		has_snapshot: true,
		plus_id: null,
		model_hash: null,
		detector_type: 'cpu',
		model_type: 'ssd',
		data: { type: 'object' }
	});
	return [
		event('a', 'person', 'front_door', ['porch', 'driveway'], 600),
		event('b', 'car', 'front_door', [], 3600),
		event('c', 'zebra', 'front_door', [], 7200)
	];
}

test.beforeAll(async () => {
	frigate = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			query: url.searchParams,
			auth: req.headers.authorization
		});
		if (req.method !== 'GET' || url.pathname !== '/api/events') {
			res.writeHead(404).end('{"message":"Not found"}');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(JSON.stringify(events()));
	});
	await new Promise<void>((resolve) => frigate.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(frigate.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => frigate.close(() => resolve()));
});

/**
 * A board with a Frigate events card and its stat variant; `fresh` adds a
 * card with other options (so another cache entry) that no one loaded yet.
 */
async function seedCards(request: APIRequestContext, fresh = false) {
	const card = (id: string, extra: Record<string, unknown> = {}) => ({
		id,
		type: 'frigate.events',
		w: 2,
		h: 2,
		options: { connection: 'cNvr', limit: 10 },
		...extra
	});
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [{ id: 'cNvr', integration: 'frigate', name: 'NVR', options: { url: base } }],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sCams',
							title: 'Cameras',
							span: 2,
							cards: [
								card('fList'),
								card('fStat', { w: 1, h: 1, variant: 'stat' }),
								...(fresh
									? [
											card('fFresh', {
												options: { connection: 'cNvr', cameras: ['garden'], limit: 5 }
											})
										]
									: [])
							]
						}
					]
				}
			]
		})
	);
}

test('a Frigate connection and an events card against a local Frigate', async ({
	page,
	request
}) => {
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
					sections: [{ id: 'sHome', title: 'House', span: 2, cards: [] }]
				}
			]
		})
	);
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Frigate' });
	await expect(form).toContainText('Port 5000 needs no login');
	await expect(form).toContainText('Port 8971');
	await form.getByLabel('Name', { exact: true }).fill('NVR');
	await form.getByLabel('Address').fill(`${base}/`);
	// No token: port 5000 needs none, and Test runs without one.
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	// An optional key that is not set is no warning.
	await expect(list.locator('.state.warn')).toHaveCount(0);
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Frigate events' })
		.click();
	const dlg = page.getByRole('dialog', { name: 'New card: Frigate events' });
	await expect(dlg.getByLabel('Frigate')).toHaveValue(/.+/);
	const cameras = dlg.getByRole('group', { name: 'Cameras' });
	await cameras.getByRole('button', { name: '+ Add' }).click();
	await cameras.getByLabel('Item 1', { exact: true }).fill('front_door');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);

	const secretPuts: string[] = [];
	page.on('request', (r) => {
		if (r.method() === 'PUT' && /\/api\/connections\/[^/]+\/secret$/.test(r.url()))
			secretPuts.push(r.url());
	});
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const view = page.locator('[data-view="list"]');
	await expect(view.getByRole('heading')).toHaveText('Frigate events');
	const items = view.locator('li');
	await expect(items).toHaveCount(3);
	await expect(items.nth(0)).toContainText('Person');
	await expect(items.nth(0)).toContainText('front_door · porch, driveway');
	await expect(items.nth(0)).toContainText('10 minutes ago');
	await expect(items.nth(1)).toContainText('Car');
	// A label NaviDock has no text for is shown as Frigate sends it.
	await expect(items.nth(2)).toContainText('zebra');
	// No images, no links.
	await expect(view.locator('img, a')).toHaveCount(0);
	expect(secretPuts).toEqual([]);

	// Every request was a GET of the last 24 h, filtered, without thumbnails
	// and without an Authorization header.
	expect(seen.length).toBeGreaterThan(1);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', path: '/api/events', auth: undefined });
		expect(r.query.get('include_thumbnails')).toBe('0');
	}
	const fetchReq = seen.at(-1)!;
	expect(fetchReq.query.get('cameras')).toBe('front_door');
	expect(fetchReq.query.get('limit')).toBe('100');
	const after = Number(fetchReq.query.get('after'));
	expect(Math.abs(after - (Date.now() / 1000 - 86400))).toBeLessThan(600);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('labels are translated and the stat counts the events', async ({ page, request }) => {
		await seedCards(request);
		await page.goto('/');
		const items = page.locator('[data-view="list"]').first().locator('li');
		await expect(items.nth(0)).toContainText('Persona');
		await expect(items.nth(1)).toContainText('Coche');
		await expect(items.nth(2)).toContainText('zebra');
		const stat = page.locator('[data-view="list"]').nth(1);
		await expect(stat).toContainText('3');
		await expect(stat).toContainText('Eventos de Frigate');
	});
});

test.describe('with login on', () => {
	test.afterEach(async ({ page }) => {
		const body = { enabled: false, guestView: false };
		let res = await page.request.put('/api/auth/settings', { data: body });
		if (res.status() === 401) {
			await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
			res = await page.request.put('/api/auth/settings', { data: body });
		}
		expect(res.ok()).toBe(true);
	});

	test('guests see no Frigate events', async ({ page, request }) => {
		await seedCards(request);
		await signIn(page);
		await page.goto('/');
		await expect(page.locator('[data-view="list"]').first().locator('li')).toHaveCount(3);

		// A card nobody loaded yet: without the private gate the guest's
		// request would fetch it from Frigate.
		await seedCards(page.request, true);
		await page.context().clearCookies();
		seen = [];
		await page.reload();
		const cards = page.locator('[data-view="list"]');
		await expect(cards).toHaveCount(3);
		for (const n of [0, 1, 2]) await expect(cards.nth(n)).toContainText('Sign in to see this card');
		await expect(cards.first().locator('li')).toHaveCount(0);
		await expect(page.getByText('front_door')).toHaveCount(0);
		expect(seen).toEqual([]);
	});
});

/** Turns login on with guest view, which signs the page's cookie jar in. */
async function signIn(page: Page) {
	const res = await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	if (!res.ok()) throw new Error(`turning login on failed: ${res.status()} ${await res.text()}`);
}
