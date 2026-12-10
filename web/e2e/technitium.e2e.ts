import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Technitium DNS integration (M19f1) against a local fake that
// requires a Bearer token, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const TOKEN = 'e2e-token-0123456789abcdef';
const BEARER = `Bearer ${TOKEN}`;
const dir = path.join(import.meta.dirname, '../../internal/integration/technitium/testdata');
const stats = readFileSync(path.join(dir, 'stats-lastday.json'));

let server: http.Server;
let base: string;
let seen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		seen.push({ method: req.method ?? '', path: req.url ?? '', auth: req.headers.authorization });
		if (req.headers.authorization !== BEARER) {
			res
				.writeHead(200, { 'Content-Type': 'application/json' })
				.end('{"status":"invalid-token","errorMessage":"Invalid token or session expired."}');
		} else if (req.method === 'GET' && req.url?.startsWith('/api/dashboard/stats/get?')) {
			res.writeHead(200, { 'Content-Type': 'application/json' }).end(stats);
		} else {
			res.writeHead(404).end();
		}
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => server.close(() => resolve()));
});

const board = (connections: unknown[] = [], cards: unknown[] = []) =>
	JSON.stringify({
		version: SCHEMA_VERSION,
		connections,
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sNet', title: 'Network', span: 3, cards }]
			}
		]
	});

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(request, board());
});

test('a Technitium DNS connection and its two cards', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Technitium DNS server' });
	await form.getByLabel('Name', { exact: true }).fill('DNS');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('API token').fill(TOKEN);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('DNS');
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['Technitium DNS: summary', 'Technitium DNS: activity']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		const dialog = page.getByRole('dialog', { name: `New card: ${name}` });
		await dialog.getByRole('button', { name: 'Apply' }).click();
		await expect(dialog).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The token is kept for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(TOKEN);
	expect(JSON.parse(text) as unknown).toMatchObject({
		connections: [{ integration: 'technitium' }]
	});

	const summary = page.locator('[data-view="counts"]');
	await expect(summary.getByRole('heading')).toHaveText('Technitium DNS: summary');
	await expect(summary.getByRole('term')).toHaveText([
		'Queries',
		'Blocked',
		'Name not found',
		'Server failures',
		'From cache',
		'Clients'
	]);
	await expect(summary.getByRole('definition')).toHaveText([
		'12,345',
		'2,469',
		'288',
		'12',
		'3,000',
		'17'
	]);

	const chart = page.locator('[data-view="chart"]');
	await expect(chart.getByRole('heading')).toHaveText('Technitium DNS: activity');
	const series = chart.getByTestId('chart-series');
	await expect(series).toHaveCount(2);
	await expect(series.nth(0)).toContainText('Queries');
	await expect(series.nth(1)).toContainText('Blocked');

	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.path).toMatch(/^\/api\/dashboard\/stats\/get\?type=Last(Hour|Day)&utc=true$/);
		expect(r.auth).toBe(BEARER);
	}
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the cards follow the language', async ({ page, request }) => {
		const conn = 'cDns';
		await seed(
			request,
			board(
				[{ id: conn, integration: 'technitium', name: 'DNS', options: { url: base } }],
				['summary', 'activity'].map((kind, i) => ({
					id: `c${i}`,
					type: `technitium.${kind}`,
					w: 2,
					h: 2,
					options: { connection: conn }
				}))
			)
		);
		const put = await request.put(`/api/connections/${conn}/secret`, { data: { value: TOKEN } });
		expect(put.ok()).toBe(true);
		await page.goto('/');

		const summary = page.locator('[data-view="counts"]');
		await expect(summary.getByRole('heading')).toHaveText('Technitium DNS: resumen');
		await expect(summary.getByRole('term').first()).toHaveText('Consultas');
		await expect(summary.getByRole('term').nth(2)).toHaveText('Nombre no encontrado');
		const series = page.locator('[data-view="chart"]').getByTestId('chart-series');
		await expect(series.nth(1)).toContainText('Bloqueadas');
	});
});
