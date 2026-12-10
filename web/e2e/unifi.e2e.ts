import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The UniFi cards against the real server (M19f2): the console is a local
// server this file starts, never the network. It answers only GET requests
// that carry the API key the host injects in `X-API-KEY`.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1000 } });

const KEY = 'e2e-unifi-key-0123456789abcdef';
const testdata = path.join(import.meta.dirname, '../../internal/integration/unifi/testdata');
const fixture = (name: string) => readFileSync(path.join(testdata, name), 'utf8');
const SITE = '11111111-1111-4111-8111-111111111111';
const GATEWAY = 'a0000000-0000-4000-8000-000000000001';
const API = '/proxy/network/integration/v1';
const COUNTS: Record<string, number> = {
	'': 41,
	"type.eq('WIRED')": 12,
	"type.eq('WIRELESS')": 27,
	"type.in('VPN','TELEPORT')": 2
};

type Seen = { method: string; path: string; key: string | undefined };
let console_: http.Server;
let base: string;
let seen: Seen[] = [];

test.beforeAll(async () => {
	const routes: Record<string, string> = {
		[`${API}/info`]: fixture('info.json'),
		[`${API}/sites`]: fixture('sites-one.json'),
		[`${API}/sites/${SITE}/devices`]: fixture('devices.json'),
		[`${API}/sites/${SITE}/devices/${GATEWAY}/statistics/latest`]: fixture('stats-gateway.json')
	};
	console_ = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const key = req.headers['x-api-key'] as string | undefined;
		seen.push({ method: req.method ?? '', path: url.pathname, key });
		if (key !== KEY) {
			res.writeHead(401).end(fixture('error-401.json'));
			return;
		}
		let body = routes[url.pathname];
		if (url.pathname === `${API}/sites/${SITE}/clients`) {
			const page = JSON.parse(fixture('clients-page.json')) as { totalCount: number };
			page.totalCount = COUNTS[url.searchParams.get('filter') ?? ''] ?? 0;
			body = JSON.stringify(page);
		}
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
	await new Promise<void>((resolve) => console_.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(console_.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => console_.close(() => resolve()));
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
					sections: [{ id: 'sHome', title: 'Home', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('UniFi devices card: connection tested in the UI, rows, and a key kept out of the config', async ({
	page,
	request
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'UniFi Network console' });
	await form.getByLabel('Name', { exact: true }).fill('Lab');
	await form.getByLabel('Console address').fill(base);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'UniFi: devices' })
		.click();
	await page
		.getByRole('dialog', { name: 'New card: UniFi: devices' })
		.getByRole('button', { name: 'Apply' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const rows = page.locator('[data-view="status"]').getByRole('listitem');
	await expect(rows).toHaveCount(13);
	await expect(rows.nth(0)).toContainText('AP Attic');
	await expect(rows.nth(0)).toContainText('Warning');
	await expect(rows.nth(1)).toContainText('AP Cellar');
	await expect(rows.nth(1)).toContainText('Error');

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	expect(text).toContain('"unifi"');

	// Test and the card sent the key under the Integration API path, and only read.
	expect(seen.length).toBeGreaterThanOrEqual(3);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', key: KEY });
		expect(r.path.startsWith(`${API}/`)).toBe(true);
	}
});

for (const [locale, t] of [
	[
		'en-US',
		{ wired: 'Wired', memory: 'Memory', down: 'Download', mbit: /^50\s+Mbit\/s$/, warn: 'Warning' }
	],
	[
		'es-ES',
		{
			wired: 'Por cable',
			memory: 'Memoria',
			down: 'Descarga',
			mbit: /^50\s+Mbit\/s$/,
			warn: 'Aviso'
		}
	]
] as const) {
	test.describe(`four cards in ${locale}`, () => {
		test.use({ locale });

		test('devices, clients, gateway and WAN show their values', async ({ page, request }) => {
			const card = (id: string, type: string, h: number) => ({
				id,
				type,
				w: 2,
				h,
				options: { connection: 'cUnifi' }
			});
			await seed(
				request,
				JSON.stringify({
					version: SCHEMA_VERSION,
					connections: [
						{ id: 'cUnifi', integration: 'unifi', name: 'Lab', options: { url: base } }
					],
					boards: [
						{
							id: 'bHome',
							slug: 'home',
							title: 'Home',
							sections: [
								{
									id: 'sNet',
									title: 'Network',
									span: 2,
									cards: [
										card('uDev', 'unifi.devices', 3),
										card('uCli', 'unifi.clients', 2),
										card('uGw', 'unifi.gateway', 2),
										card('uWan', 'unifi.wan', 3)
									]
								}
							]
						}
					]
				})
			);
			const put = await request.put('/api/connections/cUnifi/secret', { data: { value: KEY } });
			expect(put.ok()).toBe(true);

			await page.goto('/');
			const rows = page.locator('[data-view="status"]').getByRole('listitem');
			await expect(rows).toHaveCount(13);
			await expect(rows.nth(0)).toContainText('AP Attic');
			await expect(rows.nth(0)).toContainText(t.warn);

			const clients = page.locator('[data-view="counts"]');
			await expect(clients).toContainText(t.wired);
			await expect(clients).toContainText('12');
			await expect(clients).toContainText('27');

			const cpu = page.getByRole('meter', { name: 'CPU' });
			await expect(cpu).toHaveAttribute('aria-valuenow', '12');
			await expect(page.getByRole('meter', { name: t.memory })).toHaveAttribute(
				'aria-valuenow',
				'43'
			);

			const wan = page.getByTestId('chart-series').filter({ hasText: t.down });
			await expect(wan.getByTestId('chart-last')).toHaveText(t.mbit);
		});
	});
}
