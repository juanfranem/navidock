import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Emby cards against the real server (M19a1): the Emby API is served by a
// local server this file starts, never the network. It answers only GET
// requests that carry the key the host injects as X-Emby-Token.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const KEY = '0f1e2d3c4b5a69788796a5b4c3d2e1f0';
const testdata = path.join(import.meta.dirname, '../../internal/integration/emby/testdata');
const file = (name: string) => readFileSync(path.join(testdata, name));
const items = file('items-mixed.json');
const sessions = file('sessions.json');
const folders = file('media-folders.json');
const info = file('system-info.json');
const counts: Record<string, number> = { '4': 120, '5': 34, '6': 560, '7': 3 };

let emby: http.Server;
let base: string;
let seen: { method: string; path: string; token: string | string[] | undefined }[] = [];

test.beforeAll(async () => {
	emby = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, token: req.headers['x-emby-token'] });
		if (req.headers['x-emby-token'] !== KEY) {
			res.writeHead(401).end();
			return;
		}
		const parent = url.searchParams.get('ParentId') ?? '';
		const body =
			url.pathname === '/media/emby/Library/MediaFolders'
				? folders
				: url.pathname === '/media/emby/System/Info'
					? info
					: url.pathname === '/media/emby/Sessions'
						? sessions
						: url.pathname === '/media/emby/Items' && parent !== ''
							? JSON.stringify({ Items: [], TotalRecordCount: counts[parent] ?? 0 })
							: url.pathname === '/media/emby/Items'
								? items
								: undefined;
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => emby.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(emby.address() as AddressInfo).port}/media`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => emby.close(() => resolve()));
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

test('Emby cards: recently added, now playing and libraries', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Emby server' });
	await form.getByLabel('Name', { exact: true }).fill('Den');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['Emby: recently added', 'Emby: now playing', 'Emby: libraries']) {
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
	await expect(latest).toContainText('The Lantern Keeper');
	await expect(latest).toContainText('S02E05 · The Fog Bell');
	await expect(latest.getByRole('link', { name: /The Lantern Keeper/ })).toHaveAttribute(
		'href',
		`${base}/web/index.html#!/item?id=1201&serverId=9f8e7d6c5b4a39281706f5e4d3c2b1a0`
	);

	const playing = page.locator('[data-view="progress"]');
	await expect(playing.getByRole('progressbar')).toHaveCount(3);
	await expect(
		playing.getByRole('progressbar', { name: 'Progress of Harbor Lights · S02E05' })
	).toBeVisible();
	// User and device names stay out unless the card asks for them.
	await expect(playing).not.toContainText('alice');
	await expect(playing).toContainText('Emby for Android TV');

	const libs = page.locator('[data-view="counts"]');
	await expect(libs.getByRole('term')).toHaveText(['Movies', 'Shows', 'Music', 'Home videos']);
	await expect(libs.getByRole('definition')).toHaveText(['120', '34', '560', '3']);

	// The key is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', token: KEY });
	}
});
