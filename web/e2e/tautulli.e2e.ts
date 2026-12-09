import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Tautulli integration against the real server (M14c2): Tautulli
// is a local server this file starts, never the network. It answers only GET
// requests that carry the key in the `X-Api-Key` header the host injects, and
// fails any request that has the key in its address.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = 'tautulli-key-0123456789abcdef';
const testdata = path.join(import.meta.dirname, '../../internal/integration/tautulli/testdata');
const fixture = (name: string) => readFileSync(path.join(testdata, name));
const commands: Record<string, string> = {
	get_tautulli_info: 'info.json',
	get_activity: 'activity.json',
	get_history: 'history.json',
	get_recently_added: 'recently-added.json'
};

let tautulli: http.Server;
let base: string;
let seen: { method: string; url: string; key: string | undefined }[] = [];

test.beforeAll(async () => {
	tautulli = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			url: req.url ?? '',
			key: req.headers['x-api-key'] as string
		});
		if (req.headers['x-api-key'] !== KEY || (req.url ?? '').includes(KEY)) {
			res.writeHead(401).end();
			return;
		}
		const cmd = url.searchParams.get('cmd') ?? '';
		if (req.method !== 'GET' || url.pathname !== '/plex/api/v2') {
			res.writeHead(404).end();
			return;
		}
		if (cmd === 'pms_image_proxy') {
			res.writeHead(200, { 'Content-Type': 'image/jpeg' }).end(fixture('cover.jpg'));
			return;
		}
		if (!Object.hasOwn(commands, cmd)) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=UTF-8' });
		res.end(fixture(commands[cmd]));
	});
	await new Promise<void>((resolve) => tautulli.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(tautulli.address() as AddressInfo).port}/plex`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => tautulli.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	seen = [];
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
					sections: [{ id: 'sMain', title: 'Plex', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('Tautulli connection and its three cards, in English and Spanish', async ({
	page,
	request,
	browser
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Tautulli server' });
	await form.getByLabel('Name', { exact: true }).fill('Plex');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection').filter({ hasText: 'Tautulli server' })).toHaveCount(
		1
	);
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['Tautulli: activity', 'Tautulli: history', 'Tautulli: recently added']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		const card = page.getByRole('dialog', { name: `New card: ${name}` });
		await expect(card.getByLabel('Tautulli server')).toHaveValue(/.+/);
		await card.getByRole('button', { name: 'Apply' }).click();
		await expect(card).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	expect(await (await request.get('/api/config')).text()).not.toContain(KEY);

	// Activity: three streams with a bar each, user and player names hidden.
	const activity = page.locator('[data-view="progress"]');
	await expect(activity.getByRole('heading')).toHaveText('Tautulli: activity');
	const rows = activity.getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.getByRole('progressbar')).toHaveCount(3);
	await expect(rows.first().getByRole('progressbar')).toHaveAttribute('value', '42');
	await expect(activity).toContainText('The Lantern Keeper');
	await expect(activity).toContainText('Plex Web');
	await expect(activity).not.toContainText('Chrome');
	await expect(activity).not.toContainText('ben');
	// Covers load through the card's own image route and decode.
	const covers = activity.locator('img');
	await expect(covers).toHaveCount(3);
	await expect(covers.first()).toHaveAttribute(
		'src',
		/^\/api\/cards\/[A-Za-z0-9_-]+\/image\?target=rks?-[1-9][0-9]*$/
	);
	await expect
		.poll(() =>
			covers.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);

	// History: rows with the percentage watched, a link to Tautulli, no names.
	const history = page.locator('[data-view="list"]');
	await expect(history.getByRole('heading')).toHaveText('Tautulli: history');
	await expect(history.getByRole('listitem')).toHaveCount(3);
	await expect(history.getByRole('link', { name: /The Lantern Keeper/ })).toHaveAttribute(
		'href',
		`${base}/info?rating_key=1001`
	);
	await expect(history).toContainText('97%');
	await expect(history).not.toContainText('ana');

	// Recently added: a grid of covers, posters 2:3 and the album square.
	const grid = page.locator('[data-view="posters"]');
	await expect(grid.getByRole('heading')).toHaveText('Tautulli: recently added');
	await expect(grid.getByRole('listitem')).toHaveCount(4);
	const added = grid.locator('img');
	await expect(added).toHaveCount(4);
	await expect
		.poll(() =>
			added.evaluateAll((imgs) => imgs.every((i) => (i as HTMLImageElement).naturalWidth > 0))
		)
		.toBe(true);
	const box = async (name: string) =>
		(await grid.getByRole('listitem').filter({ hasText: name }).locator('.cover').boundingBox())!;
	const poster = await box('The Lantern Keeper');
	expect(poster.height / poster.width).toBeCloseTo(1.5, 1);
	const album = await box('Quiet Tides');
	expect(album.height / album.width).toBeCloseTo(1, 1);

	// Every request Tautulli saw is a GET with the key in the header only.
	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.key).toBe(KEY);
		expect(r.url).not.toContain(KEY);
		expect(r.url).toMatch(/^\/plex\/api\/v2\?cmd=/);
	}
	expect(seen.some((r) => r.url.includes('cmd=pms_image_proxy'))).toBe(true);
	// The page never talks to Tautulli itself.
	expect(await page.content()).not.toContain(KEY);

	// The same board in a Spanish browser: Spanish titles, same data.
	const context = await browser.newContext({ locale: 'es-ES' });
	const es = await context.newPage();
	await es.setViewportSize({ width: 1440, height: 900 });
	await es.goto('/');
	await expect(es.locator('[data-view="progress"]').getByRole('heading')).toHaveText(
		'Tautulli: actividad'
	);
	await expect(es.locator('[data-view="list"]').getByRole('heading')).toHaveText(
		'Tautulli: historial'
	);
	await expect(es.locator('[data-view="posters"]').getByRole('heading')).toHaveText(
		'Tautulli: añadido recientemente'
	);
	await expect(es.locator('[data-view="progress"]').getByRole('listitem')).toHaveCount(3);
	await expect(es.locator('[data-view="posters"]').getByRole('listitem')).toHaveCount(4);
	await context.close();
});
