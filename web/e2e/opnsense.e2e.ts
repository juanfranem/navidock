import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The OPNsense cards against the real server (M19f3): the firewall is a local
// server this file starts, never the network. It answers only GET requests
// that carry the key and secret the host sends as HTTP Basic.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1000 } });

const KEY = 'e2e-opnsense-key-0123456789';
const SECRET = 'e2e-opnsense-secret-abcdefghij';
const BASIC = `Basic ${Buffer.from(`${KEY}:${SECRET}`).toString('base64')}`;
const testdata = path.join(import.meta.dirname, '../../internal/integration/opnsense/testdata');
const fixture = (name: string) => readFileSync(path.join(testdata, name), 'utf8');

type Seen = { method: string; path: string; auth: string | undefined };
let firewall: http.Server;
let base: string;
let seen: Seen[] = [];
const started = Date.now();

// The counters grow by 1.25 MB per second: 10 Mbit/s whatever the clock does.
function traffic(): string {
	const sec = (Date.now() - started) / 1000;
	return JSON.stringify({
		interfaces: {
			wan: {
				name: 'WAN',
				inbytes: String(Math.round(1e9 + sec * 1.25e6)),
				outbytes: String(Math.round(2e8 + sec * 1.25e5))
			}
		},
		time: Date.now() / 1000
	});
}

test.beforeAll(async () => {
	firewall = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const auth = req.headers.authorization;
		seen.push({ method: req.method ?? '', path: url.pathname, auth });
		if (auth !== BASIC) {
			res.writeHead(401).end('{"status":401,"message":"Authentication Failed"}');
			return;
		}
		let body: string | undefined;
		if (url.pathname === '/api/routes/gateway/status') body = fixture('gateways.json');
		if (url.pathname === '/api/diagnostics/traffic/interface') body = traffic();
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
	await new Promise<void>((resolve) => firewall.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(firewall.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => firewall.close(() => resolve()));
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

test('OPNsense gateways card: connection tested in the UI, rows, and a secret kept out of the config', async ({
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
	await form.getByLabel('Service').selectOption({ label: 'OPNsense firewall' });
	await form.getByLabel('Name', { exact: true }).fill('Lab');
	await form.getByLabel('Firewall address').fill(base);
	await form.getByLabel('API key').fill(KEY);
	await form.getByLabel('API secret').fill(SECRET);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'OPNsense: gateways' })
		.click();
	await page
		.getByRole('dialog', { name: 'New card: OPNsense: gateways' })
		.getByRole('button', { name: 'Apply' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const rows = page.locator('[data-view="list"]').getByRole('listitem');
	await expect(rows).toHaveCount(8);
	await expect(rows.nth(0)).toContainText('MANUAL_OFF');
	await expect(rows.nth(0)).toHaveAttribute('data-level', 'error');
	await expect(rows.nth(2)).toContainText('BACKUP_LTE');
	await expect(rows.nth(2)).toContainText('180.5 ms · 0.0 %');
	await expect(rows.nth(2)).toHaveAttribute('data-level', 'warning');

	// The key is a normal field; the secret never reaches the config.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(SECRET);
	expect(text).toContain('"opnsense"');

	// Test and the card sent Basic to the API paths, and only read.
	expect(seen.length).toBeGreaterThanOrEqual(2);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: BASIC });
		expect(r.path.startsWith('/api/')).toBe(true);
	}
});

for (const [locale, t] of [
	['en-US', { down: 'Download', up: 'Upload', error: 'Error', warn: 'Warning' }],
	['es-ES', { down: 'Descarga', up: 'Subida', error: 'Error', warn: 'Aviso' }]
] as const) {
	test.describe(`two cards in ${locale}`, () => {
		test.use({ locale });

		test('gateways and traffic show their values', async ({ page, request }) => {
			// The speed needs two refreshes of the 30 s card.
			test.setTimeout(170_000);
			const card = (id: string, type: string, options: Record<string, unknown>) => ({
				id,
				type,
				w: 2,
				h: 3,
				options: { connection: 'cOpn', ...options }
			});
			await seed(
				request,
				JSON.stringify({
					version: SCHEMA_VERSION,
					connections: [
						{ id: 'cOpn', integration: 'opnsense', name: 'Lab', options: { url: base, key: KEY } }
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
										card('oGw', 'opnsense.gateways', {}),
										card('oTr', 'opnsense.traffic', { interface: 'wan' })
									]
								}
							]
						}
					]
				})
			);
			const put = await request.put('/api/connections/cOpn/secret', { data: { value: SECRET } });
			expect(put.ok()).toBe(true);

			// Prime the history: the first firewall read happens now, so the rate
			// (which needs two reads) shows sooner.
			expect((await request.get('/api/values?cards=oTr')).ok()).toBe(true);

			await page.goto('/');
			const rows = page.locator('[data-view="list"]').getByRole('listitem');
			await expect(rows).toHaveCount(8);
			await expect(rows.nth(0)).toContainText('MANUAL_OFF');
			await expect(rows.nth(0)).toHaveAttribute('data-level', 'error');
			await expect(rows.nth(2)).toHaveAttribute('data-level', 'warning');

			const chart = page.locator('[data-view="chart"]');
			await expect(chart.getByTestId('chart-series').filter({ hasText: t.down })).toBeVisible();
			await expect(chart.getByTestId('chart-series').filter({ hasText: t.up })).toBeVisible();

			if (locale === 'en-US') {
				// The second refresh gives the first speed: about 10 and 1 Mbit/s.
				const down = chart.getByTestId('chart-series').filter({ hasText: t.down });
				await expect(down.getByTestId('chart-last')).toHaveText(
					/^(9[.,]\d+|10([.,]\d+)?|11)\s+Mbit\/s$/,
					{ timeout: 130_000 }
				);
			}
		});
	});
}
