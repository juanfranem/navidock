import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Nextcloud and Speedtest Tracker cards against the real server (M14g2):
// both services are local servers this file starts, never the network. Each
// answers only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const NC_KEY = 'nc-e2e-token-0123456789';
const ST_KEY = '7|speedtest-e2e-token';
const integrations = path.join(import.meta.dirname, '../../internal/integration');
const fixture = (integration: string, name: string) =>
	readFileSync(path.join(integrations, integration, 'testdata', name));
const info = fixture('nextcloud', 'info.json');
const latest = fixture('speedtest', 'latest.json');
const results = fixture('speedtest', 'results.json');

type Seen = { method: string; path: string; key: string | undefined };
let nextcloud: http.Server;
let speedtest: http.Server;
let ncBase: string;
let stBase: string;
let ncSeen: Seen[] = [];
let stSeen: Seen[] = [];

function serve(
	seen: () => Seen[],
	header: string,
	want: string,
	routes: Record<string, Buffer>
): http.Server {
	return http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen().push({
			method: req.method ?? '',
			path: url.pathname,
			key: req.headers[header] as string
		});
		if (req.headers[header] !== want) {
			res.writeHead(401).end();
			return;
		}
		const body = routes[url.pathname];
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
}

test.beforeAll(async () => {
	nextcloud = serve(() => ncSeen, 'nc-token', NC_KEY, {
		'/cloud/ocs/v2.php/apps/serverinfo/api/v1/info': info
	});
	speedtest = serve(() => stSeen, 'authorization', `Bearer ${ST_KEY}`, {
		'/api/v1/results/latest': latest,
		'/api/v1/results': results
	});
	for (const s of [nextcloud, speedtest]) {
		await new Promise<void>((resolve) => s.listen(0, '127.0.0.1', resolve));
	}
	ncBase = `http://127.0.0.1:${(nextcloud.address() as AddressInfo).port}/cloud`;
	stBase = `http://127.0.0.1:${(speedtest.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	for (const s of [nextcloud, speedtest]) {
		await new Promise<void>((resolve) => s.close(() => resolve()));
	}
});

test.beforeEach(async ({ request }) => {
	ncSeen = [];
	stSeen = [];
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

/** Add a connection through the UI, test it, then add its cards and save. */
async function addCards(
	page: Page,
	o: { service: string; address: string; keyLabel: string; key: string; cards: string[] }
) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: o.service });
	await form.getByLabel('Name', { exact: true }).fill('Home');
	await form.getByLabel('Server address').fill(o.address);
	await form.getByLabel(o.keyLabel).fill(o.key);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	for (const label of o.cards) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name: label })
			.click();
		await page
			.getByRole('dialog', { name: `New card: ${label}` })
			.getByRole('button', { name: 'Apply' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
}

test('Nextcloud cards: usage numbers and system meters', async ({ page }) => {
	await addCards(page, {
		service: 'Nextcloud server',
		address: ncBase,
		keyLabel: 'Server info token',
		key: NC_KEY,
		cards: ['Nextcloud: usage', 'Nextcloud: system']
	});

	const usage = page.locator('[data-view="counts"]');
	await expect(usage.getByRole('heading')).toHaveText('Nextcloud: usage');
	await expect(usage.getByRole('term')).toHaveText([
		'Active users (24 h)',
		'Files',
		'Shares',
		'App updates'
	]);
	await expect(usage.getByRole('definition')).toHaveText(['5', /^708\.9K\s*708,860$/, '31', '2']);

	const system = page.locator('[data-view="gauge"]');
	await expect(system.getByRole('heading')).toHaveText('Nextcloud: system');
	await expect(system.getByRole('meter')).toHaveCount(3);
	await expect(system.getByRole('meter', { name: 'Memory' })).toHaveAttribute(
		'aria-valuenow',
		'28'
	);
	await expect(system.getByRole('meter', { name: 'Swap' })).toHaveAttribute('aria-valuenow', '0');
	await expect(system.getByRole('meter', { name: 'CPU load' })).toHaveAttribute(
		'aria-valuenow',
		'21'
	);

	// The Test button and both cards sent the key, and only read.
	expect(ncSeen.length).toBeGreaterThanOrEqual(3);
	for (const r of ncSeen) {
		expect(r).toMatchObject({
			method: 'GET',
			path: '/cloud/ocs/v2.php/apps/serverinfo/api/v1/info',
			key: NC_KEY
		});
	}
});

test('Speedtest cards: last test and history', async ({ page }) => {
	await addCards(page, {
		service: 'Speedtest Tracker server',
		address: stBase,
		keyLabel: 'API token',
		key: ST_KEY,
		cards: ['Speedtest: last test', 'Speedtest: history']
	});

	const last = page.locator('[data-view="counts"]');
	await expect(last.getByRole('heading')).toHaveText('Speedtest: last test');
	await expect(last.getByRole('term')).toHaveText([
		'Download (Mbps)',
		'Upload (Mbps)',
		'Ping (ms)'
	]);
	await expect(last.getByRole('definition')).toHaveText(['943', '412', '12']);

	const history = page.locator('[data-view="chart"]');
	await expect(history.getByRole('heading')).toHaveText('Speedtest: history');
	const series = history.getByTestId('chart-series');
	await expect(series).toHaveCount(2);
	await expect(series.nth(0)).toContainText('Download (Mbps)');
	await expect(series.nth(0)).toContainText(/943\s+Mbps/);
	await expect(series.nth(1)).toContainText(/412\s+Mbps/);

	for (const r of stSeen) {
		expect(r).toMatchObject({ method: 'GET', key: `Bearer ${ST_KEY}` });
	}
	expect(stSeen.some((r) => r.path === '/api/v1/results/latest')).toBe(true);
});
