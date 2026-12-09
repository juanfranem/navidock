import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Jellyfin integration against the real server (M5a): the
// Jellyfin API is served by a local server this file starts, never the
// network. It answers only requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '0f1e2d3c4b5a69788796a5b4c3d2e1f0';
const testdata = path.join(import.meta.dirname, '../../internal/integration/jellyfin/testdata');
const items = readFileSync(path.join(testdata, 'items-mixed.json'));
const info = readFileSync(path.join(testdata, 'system-info.json'));

let jellyfin: http.Server;
let base: string;
// What the local Jellyfin saw: path and Authorization header of each request.
let seen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	jellyfin = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, auth: req.headers.authorization });
		if (req.headers.authorization !== `MediaBrowser Token="${KEY}"`) {
			res.writeHead(401).end();
			return;
		}
		const body = { '/media/Items': items, '/media/System/Info': info }[url.pathname];
		if (req.method !== 'GET' || !body) {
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

test('a Jellyfin connection and a recently added card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Jellyfin server' });
	await expect(form).toContainText('Dashboard → API Keys');
	await form.getByLabel('Name', { exact: true }).fill('Living room');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('API key').fill(KEY);
	await expect(form).toContainText('The key will be sent unencrypted');
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Jellyfin server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Jellyfin: recently added', exact: true })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Jellyfin: recently added' });
	await expect(card.getByLabel('Jellyfin server')).toHaveValue(/.+/);
	await expect(card.getByLabel('Items shown')).toHaveValue('10');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	const saved = JSON.parse(text) as {
		connections: { id: string; integration: string }[];
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	const conn = saved.connections[0];
	expect(conn).toMatchObject({ integration: 'jellyfin' });
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'jellyfin.latest',
		options: { connection: conn.id }
	});

	const view = page.locator('[data-view="list"]');
	await expect(view.getByRole('link', { name: 'The Lantern Keeper' })).toHaveAttribute(
		'href',
		`${base}/web/#/details?id=a1b2c3d4e5f60718293a4b5c6d7e8f90&serverId=f0e1d2c3b4a5968778695a4b3c2d1e0f`
	);
	await expect(view).toContainText('S02E05 · The Fog Bell');
	await expect(view).toContainText('Quiet Tides');
	await expect(view.getByRole('listitem')).toHaveCount(6);
	// The item with a malformed id is shown without a link.
	await expect(view.getByText('Paper Planets')).toBeVisible();
	await expect(view.getByRole('link', { name: 'Paper Planets' })).toHaveCount(0);

	// Every request was a GET with the injected key.
	expect(seen.map((r) => r.path)).toEqual(
		expect.arrayContaining(['/media/System/Info', '/media/Items'])
	);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: `MediaBrowser Token="${KEY}"` });
	}
});
