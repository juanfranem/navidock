import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Audiobookshelf cards against the real server (M19a3): the API is served
// by a local server this file starts, never the network. It answers only GET
// requests that carry the token the host injects as a Bearer header.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const TOKEN = 'eyJhbGciOiJIUzI1NiJ9.test-token';
const testdata = path.join(
	import.meta.dirname,
	'../../internal/integration/audiobookshelf/testdata'
);
const file = (name: string) => readFileSync(path.join(testdata, name));
const routes: Record<string, Buffer> = {
	'/abs/api/libraries': file('libraries.json'),
	'/abs/api/libraries/lib_books01/items': file('items-lib_books01.json'),
	'/abs/api/libraries/lib_pods02/items': file('items-lib_pods02.json'),
	'/abs/api/me': file('me.json'),
	'/abs/api/me/items-in-progress': file('items-in-progress.json')
};

let server: http.Server;
let base: string;
let seen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, auth: req.headers.authorization });
		if (req.headers.authorization !== `Bearer ${TOKEN}`) {
			res.writeHead(401).end();
			return;
		}
		const body = routes[url.pathname];
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(server.address() as AddressInfo).port}/abs`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => server.close(() => resolve()));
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
					sections: [{ id: 'sMedia', title: 'Media', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('Audiobookshelf cards: recently added, libraries and listening', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Audiobookshelf server' });
	await form.getByLabel('Name', { exact: true }).fill('Shelf');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('API token').fill(TOKEN);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of [
		'Audiobookshelf: recently added',
		'Audiobookshelf: libraries',
		'Audiobookshelf: listening'
	]) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name, exact: true })
			.click();
		await page
			.getByRole('dialog', { name: `New card: ${name}` })
			.getByRole('button', { name: 'Apply' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const latest = page.locator('[data-view="list"]');
	await expect(latest).toContainText('The Lantern Road');
	await expect(latest.getByRole('link', { name: /The Lantern Road/ })).toHaveAttribute(
		'href',
		`${base}/item/li_book_a`
	);

	const libs = page.locator('[data-view="counts"]');
	await expect(libs.getByRole('term')).toHaveText(['Audiobooks', 'Podcasts']);
	await expect(libs.getByRole('definition')).toHaveText(['42', '7']);

	const listening = page.locator('[data-view="progress"]');
	await expect(listening.getByRole('progressbar')).toHaveCount(2);
	await expect(
		listening.getByRole('progressbar', { name: 'Progress of The Lantern Road' })
	).toBeVisible();

	// The token is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(TOKEN);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: `Bearer ${TOKEN}` });
	}
});
