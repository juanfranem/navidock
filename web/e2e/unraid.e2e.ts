import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Unraid integration against the real server (M7b): the Unraid
// GraphQL API is served by a local server this file starts, never the
// network. It answers only POSTed read queries that carry the key the host
// injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '7c1f0e2d9b8a4f6e5d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e';
const testdata = path.join(import.meta.dirname, '../../internal/integration/unraid/testdata');
const array = readFileSync(path.join(testdata, 'array.json'));
const info = readFileSync(path.join(testdata, 'info.json'));

let unraid: http.Server;
let base: string;
// What the local Unraid saw: method, path, key and the GraphQL body.
let seen: { method: string; path: string; key: string | undefined; body: string }[] = [];

test.beforeAll(async () => {
	unraid = http.createServer((req, res) => {
		const chunks: Buffer[] = [];
		req.on('data', (c: Buffer) => chunks.push(c));
		req.on('end', () => {
			const body = Buffer.concat(chunks).toString('utf8');
			const url = new URL(req.url ?? '/', 'http://localhost');
			const key = req.headers['x-api-key'] as string | undefined;
			seen.push({ method: req.method ?? '', path: url.pathname, key, body });
			if (key !== KEY) {
				res.writeHead(401).end();
				return;
			}
			if (req.method !== 'POST' || url.pathname !== '/graphql') {
				res.writeHead(404).end();
				return;
			}
			const { query } = JSON.parse(body) as { query: string };
			res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
			res.end(query.includes('array') ? array : info);
		});
	});
	await new Promise<void>((resolve) => unraid.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(unraid.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => unraid.close(() => resolve()));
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
					sections: [{ id: 'sServer', title: 'Server', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('an Unraid connection and an array card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Unraid server' });
	await expect(form).toContainText(
		'unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"'
	);
	await expect(form).toContainText('Settings → Management Access → API Keys');
	await form.getByLabel('Name', { exact: true }).fill('Tower');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Unraid server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Unraid: array' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Unraid: array' });
	await expect(card.getByLabel('Unraid server')).toHaveValue(/.+/);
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
	expect(conn).toMatchObject({ integration: 'unraid' });
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'unraid.array',
		options: { connection: conn.id }
	});

	const view = page.locator('[data-view="status"]');
	const summary = view.getByTestId('status-summary');
	await expect(summary).toContainText('tower');
	// A disabled disk turns the started array into a warning.
	await expect(summary).toContainText('Warning');
	await expect(summary).toContainText('7.6 / 12 TB');
	await expect(summary.getByRole('meter', { name: 'tower' })).toHaveAttribute(
		'aria-valuenow',
		'63'
	);
	// parity, disk1–3, cache, cache2 (the empty slot disk4 is not shown).
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(6);
	await expect(rows.nth(0)).toContainText('parity');
	await expect(rows.nth(0)).toContainText('OK');
	await expect(rows.nth(0)).toContainText('36°C');
	await expect(rows.nth(1)).toContainText('3.1 / 4 TB');
	await expect(rows.nth(1)).toContainText('34°C');
	await expect(rows.nth(3)).toContainText('disk3');
	await expect(rows.nth(3)).toContainText('Error');
	await expect(rows.nth(5)).toContainText('cache2');
	await expect(rows.nth(5)).toContainText('Warning');
	await expect(view).not.toContainText('disk4');

	// Every request was a POSTed read query to /graphql with the injected key.
	expect(seen.length).toBeGreaterThanOrEqual(2);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'POST', path: '/graphql', key: KEY });
		expect((JSON.parse(r.body) as { query: string }).query).toMatch(/^query \{/);
		expect(r.body.toLowerCase()).not.toContain('mutation');
	}
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('states, sizes and temperatures follow the language', async ({ page, request }) => {
		const card = (id: string) => ({
			id,
			type: 'unraid.array',
			w: 2,
			h: 3,
			options: { connection: 'cTower' }
		});
		await seed(
			request,
			JSON.stringify({
				version: SCHEMA_VERSION,
				connections: [
					{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } }
				],
				boards: [
					{
						id: 'bHome',
						slug: 'home',
						title: 'Home',
						sections: [
							{ id: 'sServer', title: 'Server', span: 2, cards: [card('uArray')] },
							{ id: 'sList', title: 'List', span: 1, layout: 'list', cards: [card('uRow')] }
						]
					}
				]
			})
		);
		const put = await request.put('/api/connections/cTower/secret', { data: { value: KEY } });
		expect(put.ok()).toBe(true);

		await page.goto('/');
		const view = page.locator('[data-view="status"]').first();
		const summary = view.getByTestId('status-summary');
		await expect(summary).toContainText('Aviso');
		await expect(summary).toContainText('7,6 / 12 TB');
		await expect(view.getByRole('listitem').nth(1)).toContainText('34 °C');
		await expect(view.getByRole('listitem').nth(3)).toContainText('Error');
		await expect(view.getByRole('listitem').nth(0)).toContainText('Correcto');

		// In a list section the card shows its stat: used % of the array.
		const row = page.locator('[data-view="status"]').nth(1);
		await expect(row).toContainText('tower');
		await expect(row).toContainText('63');
		await expect(row).toContainText('%');
		await expect(row.getByRole('listitem')).toHaveCount(0);
	});
});
