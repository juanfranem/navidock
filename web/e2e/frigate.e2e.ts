import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Frigate integration (M6c, M6d) against the real server and a
// local Frigate this file starts, never the network. It answers GET
// /api/events with events of the last hours, like Frigate's port 5000 (no
// login), and the snapshot and thumbnail endpoints with a tiny PNG; it
// records every request so the test can check the query, that no
// Authorization header was sent and that guests cause no request.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// The e2e data dir may already hold this user (auth.e2e.ts uses the same).
const USER = 'admin';
const PASSWORD = 'password1';

let frigate: http.Server;
let base: string;
let seen: { method: string; path: string; query: URLSearchParams; auth: string | undefined }[] = [];

/** A tiny 16x9 PNG, what the fake Frigate serves for every image. */
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAIAAAC0SDtlAAAAE0lEQVR4nGNocHAgCTGMahgUGgA0/ZABSTGDhQAAAABJRU5ErkJggg==',
	'base64'
);
const IMAGE_PATH = /^\/api\/(front_door\/latest\.jpg|events\/[^/]+\/thumbnail\.jpg)$/;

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

/** What GET /api/stats answers (M13d2): two cameras, one of them stalled, one detector. */
function stats() {
	return {
		cameras: {
			front_door: { camera_fps: 5.02, process_fps: 5.0, pid: 11 },
			garden: { camera_fps: 0.0, process_fps: 0.0, pid: 12 }
		},
		detectors: { coral: { inference_speed: 8.17, pid: 13 } },
		service: { uptime: 1000, version: '0.16.0' }
	};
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
		if (req.method === 'GET' && IMAGE_PATH.test(url.pathname)) {
			res.writeHead(200, { 'Content-Type': 'image/jpeg' });
			res.end(PNG);
			return;
		}
		if (req.method === 'GET' && url.pathname === '/api/stats') {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(JSON.stringify(stats()));
			return;
		}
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
 * card with other options (so another cache entry) that no one loaded yet,
 * `camera` a camera card, `blockRemote` turns remote images off.
 */
async function seedCards(
	request: APIRequestContext,
	fresh = false,
	{ camera = false, blockRemote = false } = {}
) {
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
			...(blockRemote ? { settings: { blockRemoteIcons: true } } : {}),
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
								card('fList', camera ? { w: 4, h: 4 } : {}),
								card('fStat', { w: 1, h: 1, variant: 'stat' }),
								...(camera
									? [
											{
												id: 'fCam',
												type: 'frigate.camera',
												w: 2,
												h: 2,
												options: { connection: 'cNvr', camera: 'front_door' }
											}
										]
									: []),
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
	await form.getByLabel('Address', { exact: true }).fill(`${base}/`);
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
	// No links; thumbnails only from NaviDock's own image route (M6d).
	await expect(view.locator('a')).toHaveCount(0);
	const thumbs = view.locator('img');
	await expect(thumbs).toHaveCount(3);
	for (const src of await thumbs.evaluateAll((els) => els.map((e) => e.getAttribute('src'))))
		expect(src).toMatch(/^\/api\/cards\/[^/]+\/image\?target=[0-9.]+-[abc]$/);
	expect(secretPuts).toEqual([]);

	// Every events request was a GET of the last 24 h, filtered, without
	// inline thumbnails and without an Authorization header.
	const eventReqs = seen.filter((r) => r.path === '/api/events');
	expect(eventReqs.length).toBeGreaterThan(1);
	expect(seen.every((r) => r.auth === undefined)).toBe(true);
	for (const r of eventReqs) {
		expect(r).toMatchObject({ method: 'GET', path: '/api/events', auth: undefined });
		expect(r.query.get('include_thumbnails')).toBe('0');
	}
	const fetchReq = eventReqs.at(-1)!;
	expect(fetchReq.query.get('cameras')).toBe('front_door');
	expect(fetchReq.query.get('limit')).toBe('100');
	const after = Number(fetchReq.query.get('after'));
	expect(Math.abs(after - (Date.now() / 1000 - 86400))).toBeLessThan(600);
});

/** Waits until every <img> of loc has loaded and has a size. */
async function expectLoaded(loc: ReturnType<Page['locator']>) {
	await expect
		.poll(() =>
			loc.evaluateAll((els) =>
				els.every(
					(e) => (e as HTMLImageElement).complete && (e as HTMLImageElement).naturalWidth > 0
				)
			)
		)
		.toBe(true);
}

test('the camera snapshot and event thumbnails come from NaviDock (M6d)', async ({
	page,
	request
}) => {
	await seedCards(request, false, { camera: true, blockRemote: true });
	seen = [];
	await page.clock.install();
	const res = await page.goto('/');
	// The CSP is unchanged: images only from NaviDock itself and data: URLs.
	expect(res?.headers()['content-security-policy']).toContain("img-src 'self' data:;");

	const camera = page.locator('[data-view="image"]');
	await expect(camera.getByRole('heading')).toHaveText('Frigate camera');
	// The snapshot is inside the live view button (M6e).
	const snap = camera.locator('img[alt="Snapshot of front_door"]');
	await expect(snap).toHaveAttribute('src', '/api/cards/fCam/image?target=front_door&v=0');
	await expect(snap).toHaveAttribute('loading', 'lazy');
	await expectLoaded(camera.locator('img'));

	// Thumbnails load from the same route even with remote images off.
	const thumbs = page.locator('[data-view="list"]').first().locator('img');
	await expect(thumbs).toHaveCount(3);
	await expectLoaded(thumbs);

	const images = seen.filter((r) => IMAGE_PATH.test(r.path));
	const snapReq = images.find((r) => r.path === '/api/front_door/latest.jpg');
	expect(snapReq?.query.get('height')).toBe('480');
	expect(images.filter((r) => r.path.endsWith('/thumbnail.jpg'))).toHaveLength(3);

	// Every 10 s the snapshot is asked for again.
	await page.clock.runFor(10_000);
	await expect(snap).toHaveAttribute('src', '/api/cards/fCam/image?target=front_door&v=1');
	await expectLoaded(camera.locator('img'));
	await expect(camera.getByRole('status')).toHaveCount(0);

	// The route answers with the checked type and strict headers.
	const img = await page.request.get('/api/cards/fCam/image?target=front_door', {
		headers: { 'Sec-Fetch-Site': 'same-origin' }
	});
	expect(img.status()).toBe(200);
	expect(img.headers()['content-type']).toBe('image/png');
	expect(img.headers()['cache-control']).toBe('no-store');
	expect(img.headers()['x-content-type-options']).toBe('nosniff');
	// A camera the card does not show is not served.
	expect((await page.request.get('/api/cards/fCam/image?target=garden')).status()).toBe(404);
});

test('a snapshot that cannot be fetched says so', async ({ page, request }) => {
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
								{
									id: 'fGone',
									type: 'frigate.camera',
									w: 2,
									h: 2,
									options: { connection: 'cNvr', camera: 'back_yard' }
								}
							]
						}
					]
				}
			]
		})
	);
	await page.goto('/');
	const camera = page.locator('[data-view="image"]');
	await expect(camera.getByRole('status')).toHaveText('Image not available');
	await expect(camera.locator('img[alt="Snapshot of back_yard"]')).toHaveCSS('opacity', '0');
	// The live view says so too (M6e).
	await camera.getByRole('button', { name: 'Live view of back_yard' }).click();
	const dlg = page.getByRole('dialog', { name: 'back_yard' });
	await expect(dlg.getByRole('status')).toHaveText('Image not available');
	await expect(dlg).not.toContainText('Updated');
});

/** A board with one Frigate stats card (M13d2). */
async function seedStats(request: APIRequestContext) {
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
								{
									id: 'fStats',
									type: 'frigate.stats',
									w: 2,
									h: 3,
									options: { connection: 'cNvr' }
								}
							]
						}
					]
				}
			]
		})
	);
}

test('the stats card shows camera frame rates and detector speeds (M13d2)', async ({
	page,
	request
}) => {
	await seedStats(request);
	seen = [];
	await page.goto('/');
	const view = page.locator('[data-view="entities"]');
	await expect(view.getByRole('heading')).toHaveText('Frigate stats');
	const rows = view.getByTestId('entity');
	await expect(rows).toHaveCount(3);
	await expect(rows.nth(0)).toContainText('front_door');
	await expect(rows.nth(0)).toContainText('5.02 fps');
	await expect(rows.nth(1)).toContainText('garden');
	await expect(rows.nth(1)).toContainText('Unavailable');
	await expect(rows.nth(2)).toContainText('coral');
	await expect(rows.nth(2)).toContainText('8.17 ms');
	await expect(view.locator('[data-icon="camera"]')).toHaveCount(2);
	// One read-only GET per refresh, no token (port 5000), nothing else.
	const reqs = seen.filter((r) => r.path === '/api/stats');
	expect(reqs.length).toBeGreaterThan(0);
	expect(seen.every((r) => r.method === 'GET' && r.path === '/api/stats')).toBe(true);
	expect(seen.every((r) => r.auth === undefined)).toBe(true);
});

/** The live view requests the page sends (M6e), in order. */
function liveRequests(page: Page): string[] {
	const out: string[] = [];
	page.on('request', (r) => {
		const u = new URL(r.url());
		if (u.pathname === '/api/cards/fCam/image' && u.searchParams.get('live') === '1')
			out.push(u.search);
	});
	return out;
}

test('the camera opens a live view refreshed every 2 s (M6e)', async ({ page, request }) => {
	await seedCards(request, false, { camera: true });
	await page.clock.install();
	const live = liveRequests(page);
	await page.goto('/');
	const camera = page.locator('[data-view="image"]');
	await expectLoaded(camera.locator('img'));
	const open = camera.getByRole('button', { name: 'Live view of front_door' });
	await expect(open).toHaveAttribute('aria-haspopup', 'dialog');
	expect(live).toEqual([]);

	await open.click();
	const dlg = page.getByRole('dialog', { name: 'front_door' });
	await expect(dlg).toBeVisible();
	// Modal: the browser keeps focus inside and makes the page inert.
	expect(await dlg.evaluate((d) => d.matches(':modal'))).toBe(true);
	const frame = dlg.locator('img[alt="Snapshot of front_door"]');
	await expect(frame).toHaveAttribute('src', '/api/cards/fCam/image?target=front_door&live=1&v=0');
	await expectLoaded(frame);
	await expect(dlg).toContainText('Updated');

	// A new frame 2 s after the previous one loaded, one request at a time.
	await page.clock.runFor(2000);
	await expect(frame).toHaveAttribute('src', /&v=1$/);
	await expectLoaded(frame);
	await page.clock.runFor(2000);
	await expect(frame).toHaveAttribute('src', /&v=2$/);
	await expectLoaded(frame);
	expect(live).toEqual([
		'?target=front_door&live=1&v=0',
		'?target=front_door&live=1&v=1',
		'?target=front_door&live=1&v=2'
	]);

	// Pause stops it, Resume asks for a frame at once.
	await dlg.getByRole('button', { name: 'Pause' }).click();
	await expect(dlg.getByRole('status')).toHaveText('Paused');
	await page.clock.runFor(6000);
	expect(live).toHaveLength(3);
	await dlg.getByRole('button', { name: 'Resume' }).click();
	await expect(frame).toHaveAttribute('src', /&v=3$/);
	await expectLoaded(frame);
	await expect(dlg.getByRole('status')).toHaveCount(0);

	// Escape closes it, focus goes back to the snapshot, no more requests.
	await page.keyboard.press('Escape');
	await expect(dlg).toHaveCount(0);
	await expect(open).toBeFocused();
	const n = live.length;
	await page.clock.runFor(10_000);
	expect(live).toHaveLength(n);

	// The keyboard opens it; the Close button closes it.
	await page.keyboard.press('Enter');
	await expect(dlg).toBeVisible();
	await dlg.getByRole('button', { name: 'Close' }).click();
	await expect(dlg).toHaveCount(0);
	await expect(open).toBeFocused();
	const m = live.length;
	await page.clock.runFor(10_000);
	expect(live).toHaveLength(m);

	// No live view in edit mode.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Live view of front_door' })).toHaveCount(0);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the live view is translated (M6e)', async ({ page, request }) => {
		await seedCards(request, false, { camera: true });
		await page.goto('/');
		await page.getByRole('button', { name: 'Vista en directo de front_door' }).click();
		const dlg = page.getByRole('dialog', { name: 'front_door' });
		await expectLoaded(dlg.locator('img[alt="Imagen de front_door"]'));
		await expect(dlg).toContainText('Actualizado a las');
		await dlg.getByRole('button', { name: 'Pausar' }).click();
		await expect(dlg.getByRole('status')).toHaveText('En pausa');
		await expect(dlg.getByRole('button', { name: 'Reanudar' })).toBeVisible();
		await dlg.getByRole('button', { name: 'Cerrar' }).click();
		await expect(dlg).toHaveCount(0);
	});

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

	test('guests get no camera image and Frigate sees no request (M6d)', async ({
		page,
		request
	}) => {
		await seedCards(request, false, { camera: true });
		await signIn(page);
		await page.goto('/');
		await expectLoaded(page.locator('[data-view="image"] img'));

		await page.context().clearCookies();
		seen = [];
		await page.reload();
		const camera = page.locator('[data-view="image"]');
		await expect(camera).toContainText('Sign in to see this card');
		await expect(page.locator('main img')).toHaveCount(0);
		const res = await page.request.get('/api/cards/fCam/image?target=front_door');
		expect(res.status()).toBe(401);
		expect(await res.text()).not.toContain('PNG');
		expect(seen).toEqual([]);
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

	test('guests see no Frigate stats, signed-in users do (M13d2)', async ({ page, request }) => {
		await seedStats(request);
		await signIn(page);
		seen = [];
		await page.goto('/');
		const view = page.locator('[data-view="entities"]');
		await expect(view.getByTestId('entity')).toHaveCount(3);
		await expect(view).toContainText('5.02 fps');
		expect(seen.some((r) => r.path === '/api/stats')).toBe(true);

		await page.context().clearCookies();
		seen = [];
		await page.reload();
		await expect(page.locator('main')).toContainText('Sign in to see this card');
		await expect(page.getByTestId('entity')).toHaveCount(0);
		await expect(page.getByText('front_door')).toHaveCount(0);
		await expect(page.getByText('fps')).toHaveCount(0);
		expect(seen).toEqual([]);
	});

	test("guests' config has no Frigate address or camera names (#81)", async ({ page, request }) => {
		await seedCards(request, false, { camera: true });
		await signIn(page);
		const full = await (await page.request.get('/api/config')).text();
		expect(full).toContain(base);
		expect(full).toContain('front_door');

		await page.context().clearCookies();
		const res = await page.request.get('/api/config');
		expect(res.ok()).toBe(true);
		const text = await res.text();
		expect(text).not.toContain(new URL(base).host);
		expect(text).not.toContain('front_door');
		const doc = JSON.parse(text) as { connections?: unknown };
		expect(doc.connections).toEqual([
			{ id: 'cNvr', integration: 'frigate', name: 'NVR', options: {} }
		]);

		// The guest dashboard still renders its layout and cards.
		await page.goto('/');
		await expect(page.getByRole('heading', { name: 'Cameras' })).toBeVisible();
		await expect(page.locator('[data-view="image"]')).toContainText('Sign in to see this card');
		await expect(page.locator('[data-view="list"]').first()).toContainText(
			'Sign in to see this card'
		);
	});

	test('a page that still thinks it is signed in never edits the guest copy (#81)', async ({
		page,
		request
	}) => {
		await seedCards(request, false, { camera: true });
		await signIn(page);
		await page.context().clearCookies();
		// The session expired, but the page's session answer is old: it still
		// names a user, while /api/config sends the guest copy.
		let sessions = 0;
		await page.route('/api/auth/session', (route) => {
			sessions++;
			return route.fulfill({
				json: {
					enabled: true,
					guestView: true,
					user: { name: USER, source: 'session' },
					sso: null
				}
			});
		});
		const config = page.waitForResponse('/api/config');
		await page.goto('/');
		expect((await config).headers()['x-navidock-redacted']).toBe('1');
		await expect(page.getByRole('heading', { name: 'Cameras' })).toBeVisible();
		// The guest copy asks for the session again, once, and offers no editing.
		await expect.poll(() => sessions).toBe(2);
		await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Export' })).toHaveCount(0);
		await page.waitForTimeout(500);
		expect(sessions).toBe(2);
	});
});

/** Turns login on with guest view, which signs the page's cookie jar in. */
async function signIn(page: Page) {
	const res = await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	if (!res.ok()) throw new Error(`turning login on failed: ${res.status()} ${await res.text()}`);
}
