import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Jackett and Tdarr cards against the real server (M19c): both APIs are
// served by a local server this file starts, never the network. Jackett's key
// must arrive as the `apikey` query parameter, Tdarr's as `x-api-key`.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const JACKETT_KEY = '0123456789abcdef0123456789abcdef';
const TDARR_KEY = 'tdarr-e2e-key-123';
const read = (integration: string, name: string) =>
	readFileSync(
		path.join(import.meta.dirname, '../../internal/integration', integration, 'testdata', name)
	);
const indexers = read('jackett', 'indexers.json');
const statistics = read('tdarr', 'statistics.json');

let server: http.Server;
let base: string;
let seen: { method: string; path: string; apikey: string | null; header: string | undefined }[] =
	[];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const header = req.headers['x-api-key'] as string | undefined;
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			apikey: url.searchParams.get('apikey'),
			header
		});
		let body: Buffer | undefined;
		if (url.pathname === '/jackett/api/v2.0/indexers' && req.method === 'GET') {
			if (url.searchParams.get('apikey') !== JACKETT_KEY) {
				res.writeHead(401).end();
				return;
			}
			body = indexers;
		} else if (url.pathname === '/tdarr/api/v2/cruddb' && req.method === 'POST') {
			if (header !== TDARR_KEY) {
				res.writeHead(401).end();
				return;
			}
			body = statistics;
		}
		if (body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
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

test('Jackett and Tdarr cards: counts and indexer status', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });

	const addConnection = async (service: string, name: string, url: string, key: string) => {
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: service });
		await form.getByLabel('Name', { exact: true }).fill(name);
		await form.getByLabel('Server address').fill(url);
		await form.getByLabel(/^API key/).fill(key);
		await form.getByRole('button', { name: 'Apply' }).click();
	};
	await addConnection('Jackett server', 'Indexers', `${base}/jackett`, JACKETT_KEY);
	await addConnection('Tdarr server', 'Transcoder', `${base}/tdarr`, TDARR_KEY);
	await list.getByRole('button', { name: 'Close' }).click();

	const addCard = async (name: string, connection: string) => {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name, exact: true })
			.click();
		const dialog = page.getByRole('dialog', { name: `New card: ${name}` });
		// Only the connections of the card's own service are offered, so the
		// single one is already chosen.
		await expect(dialog).toContainText(connection);
		await dialog.getByRole('button', { name: 'Apply' }).click();
	};
	await addCard('Jackett: indexers', 'Indexers');
	await addCard('Jackett: indexer status', 'Indexers');
	await addCard('Tdarr: queue', 'Transcoder');
	await addCard('Tdarr: space saved', 'Transcoder');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const counts = page.locator('[data-view="counts"]');
	await expect(counts).toHaveCount(3);
	await expect(counts.nth(0).getByRole('term')).toHaveText(['Indexers', 'With errors']);
	await expect(counts.nth(0).getByRole('definition')).toHaveText(['4', '2']);
	await expect(counts.nth(1).getByRole('term')).toHaveText([
		'Transcode queue',
		'Health-check queue',
		'Errors'
	]);
	await expect(counts.nth(1).getByRole('definition')).toHaveText(['37', '12', '7']);
	await expect(counts.nth(2).getByRole('definition')).toHaveText(['812', '1,384']);

	const status = page.locator('[data-view="status"]');
	await expect(status).toContainText('Broken One');
	await expect(status).toContainText('Zeta Tracker');
	await expect(status).toContainText('Example Hub');

	// The keys are stored for the connections, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(JACKETT_KEY);
	expect(text).not.toContain(TDARR_KEY);
	expect(seen.some((r) => r.path.startsWith('/jackett') && r.apikey === JACKETT_KEY)).toBe(true);
	for (const r of seen) {
		if (r.path.startsWith('/tdarr')) expect(r).toMatchObject({ header: TDARR_KEY, apikey: null });
	}
});
