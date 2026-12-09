import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { APIRequestContext, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Plex integration (M14d) against the real server and a fake Plex
// this file starts, never the network. It answers only GET requests that carry
// the token the host injects as the `X-Plex-Token` header, from the handcrafted
// fixtures of the Go package, and a tiny JPEG for every cover.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// The e2e data dir may already hold this user (auth.e2e.ts uses the same).
const USER = 'admin';
const PASSWORD = 'password1';
const TOKEN = 'plex-token-0123456789abcdef';
const testdata = path.join(import.meta.dirname, '../../internal/integration/plex/testdata');
const fixture = (name: string) => readFileSync(path.join(testdata, name));

/** A 1×1 JPEG the browser decodes. */
const JPEG = Buffer.from(
	'/9j/4AAQSkZJRgABAQEASABIAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=',
	'base64'
);

type Seen = { method: string; path: string; token: string | undefined; url: string };
let plex: http.Server;
let base: string;
let seen: Seen[] = [];

test.beforeAll(async () => {
	plex = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			token: req.headers['x-plex-token'] as string | undefined,
			url: req.url ?? ''
		});
		if (req.headers['x-plex-token'] !== TOKEN) {
			res.writeHead(401, { 'Content-Type': 'text/html' }).end('<h1>401 Unauthorized</h1>');
			return;
		}
		const json = (name: string) => {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(fixture(name));
		};
		const section = /^\/library\/sections\/([123])\/all$/.exec(url.pathname);
		if (req.method !== 'GET') {
			res.writeHead(405).end();
		} else if (url.pathname === '/library/sections/all') {
			json('sections.json');
		} else if (url.pathname === '/status/sessions') {
			json('sessions.json');
		} else if (section && req.headers['x-plex-container-size'] === '0') {
			json(`section-count-${section[1]}.json`);
		} else if (section) {
			json(
				[
					'',
					'section-latest-movies.json',
					'section-latest-episodes.json',
					'section-latest-albums.json'
				][Number(section[1])]
			);
		} else if (url.pathname === '/photo/:/transcode') {
			res.writeHead(200, { 'Content-Type': 'image/jpeg' });
			res.end(JPEG);
		} else {
			res.writeHead(404).end();
		}
	});
	await new Promise<void>((resolve) => plex.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(plex.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => plex.close(() => resolve()));
});

test.beforeEach(() => {
	seen = [];
});

/** A board with the three cards and a Plex connection with its token saved. */
async function seedBoard(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [{ id: 'cPlex', integration: 'plex', name: 'Plex', options: { url: base } }],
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
									id: 'pNow',
									type: 'plex.now-playing',
									w: 2,
									h: 3,
									options: { connection: 'cPlex' }
								},
								{
									id: 'pLatest',
									type: 'plex.latest',
									w: 4,
									h: 3,
									options: { connection: 'cPlex' }
								},
								{
									id: 'pLibs',
									type: 'plex.libraries',
									w: 2,
									h: 2,
									options: { connection: 'cPlex' }
								}
							]
						}
					]
				}
			]
		})
	);
	const put = await request.put('/api/connections/cPlex/secret', { data: { value: TOKEN } });
	expect(put.ok()).toBe(true);
}

/** Every request Plex saw was a GET with the token as a header and not in the address. */
function expectOnlyGetsWithTheTokenHeader() {
	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.token).toBe(TOKEN);
		expect(r.url).not.toContain(TOKEN);
		expect(r.url.toLowerCase()).not.toContain('plex.tv');
	}
}

test('a Plex connection with its warning, and the three cards', async ({ page, request }) => {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sMedia', title: 'Media', span: 4, cards: [] }]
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
	await form.getByLabel('Service').selectOption({ label: 'Plex server' });
	await form.getByLabel('Name', { exact: true }).fill('Plex');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('Plex token').fill(TOKEN);
	// The warning about the whole account is on the form, before anything is saved.
	const warning = form.getByText(
		/^A Plex token gives access to your whole Plex account, not only this server\. NaviDock sends it only to the server address above, never to plex\.tv\./
	);
	await expect(warning).toBeVisible();
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection').filter({ hasText: 'Plex server' })).toHaveCount(1);
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['Plex: now playing', 'Plex: recently added', 'Plex: libraries']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		const card = page.getByRole('dialog', { name: `New card: ${name}` });
		await expect(card.getByLabel('Plex server')).toHaveValue(/.+/);
		await card.getByRole('button', { name: 'Apply' }).click();
		await expect(card).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The token is stored for the connection, not in the document.
	expect(await (await request.get('/api/config')).text()).not.toContain(TOKEN);

	await expectCards(page);
	expectOnlyGetsWithTheTokenHeader();
});

/** What the three cards show with the fixtures, in English. */
async function expectCards(page: Page) {
	const bars = page.locator('[data-view="progress"]');
	await expect(bars.getByRole('heading')).toHaveText('Plex: now playing');
	const rows = bars.getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.nth(0).getByRole('progressbar')).toHaveAttribute('value', '25');
	await expect(rows.nth(1).getByRole('progressbar')).toHaveAttribute('value', '40');
	await expect(rows.nth(0)).toContainText('Plex for Android');
	// Names are opt-in: no user or device in the rows.
	await expect(bars).not.toContainText('alice');
	await expect(bars).not.toContainText('Living Room TV');

	const grid = page.locator('[data-view="posters"]');
	await expect(grid.getByRole('heading')).toHaveText('Plex: recently added');
	await expect(grid.getByRole('listitem')).toHaveCount(6);
	await expect(grid).toContainText('Harbor Lights');
	await expect(grid).toContainText('Quiet Tides');
	const covers = grid.locator('img');
	await expect(covers).toHaveCount(5);
	await expect
		.poll(() =>
			covers.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);
	for (const img of await covers.all()) {
		await expect(img).toHaveAttribute(
			'src',
			/^\/api\/cards\/[A-Za-z0-9_-]+\/image\?target=[ps]-\d+-\d+$/
		);
	}

	const counts = page.locator('[data-view="counts"]');
	await expect(counts.getByRole('term')).toHaveText(['Movies', 'TV Shows', 'Music']);
	await expect(counts.getByRole('definition')).toHaveText(['1,284', '96', '412']);
}

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });
	test('the cards are translated', spanish);
});

async function spanish({ page, request }: { page: Page; request: APIRequestContext }) {
	await seedBoard(request);
	await page.goto('/');
	await expect(page.locator('[data-view="progress"]').getByRole('heading')).toHaveText(
		'Plex: reproduciendo ahora'
	);
	await expect(page.locator('[data-view="posters"]').getByRole('heading')).toHaveText(
		'Plex: añadido recientemente'
	);
	await expect(page.locator('[data-view="counts"]').getByRole('heading')).toHaveText(
		'Plex: bibliotecas'
	);
	await expect(page.locator('[data-view="progress"]').getByRole('listitem')).toHaveCount(3);
	await expect(page.locator('[data-view="posters"]').getByRole('listitem')).toHaveCount(6);
	await expect(page.locator('[data-view="counts"]').getByRole('definition')).toHaveText([
		'1284',
		'96',
		'412'
	]);
	expectOnlyGetsWithTheTokenHeader();
}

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

	test('guests see no streams and no covers, and cause no request', async ({ page, request }) => {
		await seedBoard(request);
		const res = await page.request.put('/api/auth/settings', {
			data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
		});
		expect(res.ok()).toBe(true);
		await page.goto('/');
		await expect(page.locator('[data-view="progress"]').getByRole('listitem')).toHaveCount(3);
		await expect(page.locator('[data-view="posters"] img')).toHaveCount(5);

		await expect
			.poll(() =>
				page
					.locator('[data-view="posters"] img')
					.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
			)
			.toBe(true);
		await page.context().clearCookies();
		seen = [];
		await page.reload();
		await expect(page.locator('[data-view="progress"]')).toContainText('Sign in to see this card');
		await expect(page.locator('[data-view="progress"]').getByRole('listitem')).toHaveCount(0);
		const grid = page.locator('[data-view="posters"]');
		await expect(grid.getByRole('listitem')).toHaveCount(6);
		await expect(grid.locator('img')).toHaveCount(0);
		await expect(grid.locator('.placeholder')).toHaveCount(6);
		await expect(grid).toContainText('Harbor Lights');
		const image = await page.request.get('/api/cards/pLatest/image?target=p-101-1760000101');
		expect(image.status()).toBe(401);
		// Nothing was asked of Plex for the guest: no sessions, no covers.
		expect(
			seen.filter((r) => r.path === '/status/sessions' || r.path.startsWith('/photo'))
		).toEqual([]);
		// The guest's config has neither the server's address nor the token.
		const config = await (await page.request.get('/api/config')).text();
		expect(config).not.toContain(new URL(base).host);
		expect(config).not.toContain(TOKEN);
	});
});
