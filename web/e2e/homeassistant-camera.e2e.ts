import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext, Locator, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Home Assistant camera card (M13a1, ADR 0065, ADR 0061 Q6) against the
// real server and a local Home Assistant this file starts, never the network.
// It answers the state of camera.porch and its camera_proxy snapshot, only to
// the bearer token the host injects, and records every request so the test can
// check that guests cause none.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// The e2e data dir may already hold this user (auth.e2e.ts uses the same).
const USER = 'admin';
const PASSWORD = 'password1';
// A made-up long-lived access token.
const TOKEN = 'eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay1lMmUifQ.bm90LWEtcmVhbC10b2tlbg';

/** A tiny 16x9 PNG, what the fake Home Assistant serves as the snapshot. */
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAIAAAC0SDtlAAAAE0lEQVR4nGNocHAgCTGMahgUGgA0/ZABSTGDhQAAAABJRU5ErkJggg==',
	'base64'
);

let ha: http.Server;
let base: string;
let seen: { method: string; path: string; query: URLSearchParams; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	ha = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			query: url.searchParams,
			auth: req.headers.authorization
		});
		if (req.headers.authorization !== `Bearer ${TOKEN}`) {
			res.writeHead(401).end('{"message":"Unauthorized"}');
			return;
		}
		if (req.method === 'GET' && url.pathname === '/api/') {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end('{"message":"API running."}');
		} else if (req.method === 'GET' && url.pathname === '/api/states/camera.porch') {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(
				JSON.stringify({
					entity_id: 'camera.porch',
					state: 'idle',
					attributes: { friendly_name: 'Porch camera' }
				})
			);
		} else if (req.method === 'GET' && url.pathname === '/api/camera_proxy/camera.porch') {
			res.writeHead(200, { 'Content-Type': 'image/jpeg' });
			res.end(PNG);
		} else {
			res.writeHead(404).end('{"message":"Entity not found."}');
		}
	});
	await new Promise<void>((resolve) => ha.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(ha.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => ha.close(() => resolve()));
});

/** A board with a camera card, an entities card and a camera card in a small cell. */
async function seedCards(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cHome', integration: 'homeassistant', name: 'House', options: { url: base } }
			],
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
									id: 'hCam',
									type: 'homeassistant.camera',
									w: 2,
									h: 2,
									options: { connection: 'cHome', entity: 'camera.porch' }
								},
								{
									id: 'hEnt',
									type: 'homeassistant.entities',
									w: 2,
									h: 2,
									options: { connection: 'cHome', entities: ['camera.porch'] }
								}
							]
						}
					]
				}
			]
		})
	);
	const res = await request.put('/api/connections/cHome/secret', { data: { value: TOKEN } });
	if (!res.ok()) throw new Error(`saving the token failed: ${res.status()} ${await res.text()}`);
}

/** Resolves when every image in loc has loaded with a size. */
async function expectLoaded(loc: Locator) {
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

const cameraRequests = () => seen.filter((r) => r.path.startsWith('/api/camera_proxy/'));

test('a signed-in user sees the camera snapshot, fetched through NaviDock', async ({
	page,
	request
}) => {
	await seedCards(request);
	seen = [];
	await page.clock.install();
	await page.goto('/');
	const camera = page.locator('[data-view="image"]');
	await expect(camera.getByRole('heading')).toHaveText('Home Assistant camera');
	const snap = camera.locator('img[alt="Snapshot of Porch camera"]');
	// The browser only ever names the card and the entity, on NaviDock's origin.
	await expect(snap).toHaveAttribute('src', '/api/cards/hCam/image?target=camera.porch&v=0');
	await expectLoaded(camera.locator('img'));
	// The same-origin page never learns the address nor the token of HA.
	expect(await page.content()).not.toContain(TOKEN);
	expect(await page.content()).not.toContain(base);

	const first = cameraRequests();
	expect(first).toHaveLength(1);
	expect(first[0].auth).toBe(`Bearer ${TOKEN}`);
	expect(first[0].query.get('width')).toBe('854');
	expect(first[0].query.get('height')).toBe('480');

	// Every 10 s the snapshot is asked for again.
	await page.clock.runFor(10_000);
	await expect(snap).toHaveAttribute('src', '/api/cards/hCam/image?target=camera.porch&v=1');
	await expectLoaded(camera.locator('img'));
	await expect(camera.getByRole('status')).toHaveCount(0);

	// The route answers with the checked type and strict headers; only the
	// saved camera is served, never another entity.
	const img = await page.request.get('/api/cards/hCam/image?target=camera.porch', {
		headers: { 'Sec-Fetch-Site': 'same-origin' }
	});
	expect(img.status()).toBe(200);
	expect(img.headers()['content-type']).toBe('image/png');
	expect(img.headers()['cache-control']).toBe('no-store');
	expect(img.headers()['x-content-type-options']).toBe('nosniff');
	for (const target of ['camera.garage', 'light.kitchen'])
		expect((await page.request.get(`/api/cards/hCam/image?target=${target}`)).status()).toBe(404);
	expect((await page.request.get('/api/cards/hEnt/image?target=camera.porch')).status()).toBe(404);
});

test('the camera card fits one column and a small cell', async ({ page, request }) => {
	await seedCards(request);
	await page.setViewportSize({ width: 360, height: 800 });
	await page.goto('/');
	const camera = page.locator('[data-view="image"]');
	await expectLoaded(camera.locator('img'));
	const box = await camera.boundingBox();
	const view = page.viewportSize();
	expect(box && view && box.x >= 0 && box.x + box.width <= view.width).toBe(true);
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});

test('the card form says only signed-in users see the camera card', async ({ page, request }) => {
	await seedCards(request);
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Home Assistant camera' })
		.click();
	const dlg = page.getByRole('dialog', { name: 'New card: Home Assistant camera' });
	await expect(dlg).toContainText('Only signed-in users see this card');
	await expect(dlg.getByLabel('Camera entity')).toBeVisible();
	await dlg.getByLabel('Camera entity').fill('camera.porch');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);

	// The entities card of the same integration says nothing of the kind.
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Home Assistant entities' })
		.click();
	await expect(
		page.getByRole('dialog', { name: 'New card: Home Assistant entities' })
	).not.toContainText('Only signed-in users');
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its hint are translated', async ({ page, request }) => {
		await seedCards(request);
		await page.goto('/');
		const camera = page.locator('[data-view="image"]');
		await expect(camera.getByRole('heading')).toHaveText('Cámara de Home Assistant');
		await expectLoaded(camera.locator('img'));
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page.getByRole('button', { name: '+ Añadir tarjeta' }).click();
		await page
			.getByRole('dialog', { name: '¿Qué tipo de tarjeta?' })
			.getByRole('button', { name: 'Cámara de Home Assistant' })
			.click();
		const dlg = page.getByRole('dialog', { name: 'Nueva tarjeta: Cámara de Home Assistant' });
		await expect(dlg).toContainText('Solo los usuarios con sesión iniciada ven esta tarjeta');
		await expect(dlg.getByLabel('Entidad de la cámara')).toBeVisible();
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

	test('guests see no camera, no name and no picture, and HA sees no request', async ({
		page,
		request
	}) => {
		await seedCards(request);
		await signIn(page);
		await page.goto('/');
		await expectLoaded(page.locator('[data-view="image"] img'));
		expect(await page.request.get('/api/config').then((r) => r.text())).toContain('camera.porch');

		await page.context().clearCookies();
		seen = [];
		await page.reload();
		const camera = page.locator('[data-view="image"]');
		await expect(camera).toContainText('Sign in to see this card');
		await expect(page.locator('main img')).toHaveCount(0);
		await expect(camera.getByText('Porch camera')).toHaveCount(0);
		await expect(camera.locator('img')).toHaveCount(0);

		const res = await page.request.get('/api/cards/hCam/image?target=camera.porch');
		expect(res.status()).toBe(401);
		expect(await res.text()).not.toContain('PNG');

		// The guest copy of the config keeps the layout but not the options.
		const doc = JSON.parse(await (await page.request.get('/api/config')).text()) as {
			boards: { sections: { cards: { id: string; options: unknown }[] }[] }[];
		};
		const cards = doc.boards[0].sections[0].cards;
		expect(cards.find((c) => c.id === 'hCam')?.options).toEqual({});
		// The entities card of the same integration stays public.
		expect(cards.find((c) => c.id === 'hEnt')?.options).toEqual({
			connection: 'cHome',
			entities: ['camera.porch']
		});

		// No picture and no state of the camera was asked of Home Assistant for
		// the guest (the entities card may ask for the state it names).
		expect(cameraRequests()).toEqual([]);
		const values = await (await page.request.get('/api/values?cards=hCam')).text();
		expect(values).toContain('sign_in_required');
		expect(values).not.toContain('Porch camera');
	});
});

/** Turns login on with guest view, which signs the page's cookie jar in. */
async function signIn(page: Page) {
	const res = await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	if (!res.ok()) throw new Error(`turning login on failed: ${res.status()} ${await res.text()}`);
}
