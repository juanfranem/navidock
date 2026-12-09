import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { APIRequestContext } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Docker containers card against the real server (M14f): the socket proxy
// is a local server this file starts, never the network. It answers only
// `GET /containers/json` and refuses anything else with 403, as a proxy with
// POST off does.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const containers = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/docker/testdata/containers.json')
);

type Seen = { method: string; path: string; auth: string | undefined };
let proxy: http.Server;
let base: string;
let seen: Seen[] = [];

test.beforeAll(async () => {
	proxy = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, auth: req.headers.authorization });
		if (req.method !== 'GET' || url.pathname !== '/containers/json') {
			res.writeHead(403).end('403 Forbidden\n');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(containers);
	});
	await new Promise<void>((resolve) => proxy.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(proxy.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => proxy.close(() => resolve()));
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

test('Docker containers card: connection with no key, rows and stat', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Docker socket proxy' });
	await form.getByLabel('Name', { exact: true }).fill('Lab');
	await form.getByLabel('Proxy address').fill(base);
	// No key to type for this service.
	await expect(form.getByText('Saved', { exact: false })).toHaveCount(0);
	await expect(form.locator('input[type="password"]')).toHaveCount(0);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Docker: containers' })
		.click();
	await page
		.getByRole('dialog', { name: 'New card: Docker: containers' })
		.getByRole('button', { name: 'Apply' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const view = page.locator('[data-view="status"]');
	await expect(view.getByRole('heading')).toHaveText('127.0.0.1');
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(9);
	await expect(rows.nth(0)).toContainText('authelia');
	await expect(rows.nth(0)).toContainText('Running');
	await expect(rows.nth(2)).toContainText('cadvisor');
	await expect(rows.nth(2)).toContainText('Paused');
	await expect(rows.nth(4)).toContainText('gitea');
	await expect(rows.nth(4)).toContainText('Stopped');
	await expect(view).not.toContainText('bad-id');

	const stored = await (await request.get('/api/config')).text();
	expect(stored).toContain('"docker"');

	expect(seen.length).toBeGreaterThanOrEqual(2);
	for (const r of seen) {
		expect(r).toEqual({ method: 'GET', path: '/containers/json', auth: undefined });
	}
});

/** A board with the list card and the same card as a stat tile. */
async function seedBoard(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cDocker', integration: 'docker', name: 'Proxy', options: { url: base } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sServer',
							title: 'Server',
							span: 2,
							cards: [
								{
									id: 'dCont',
									type: 'docker.containers',
									w: 2,
									h: 3,
									options: { connection: 'cDocker' }
								},
								{
									id: 'dStat',
									type: 'docker.containers',
									w: 1,
									h: 1,
									variant: 'stat',
									options: { connection: 'cDocker' }
								}
							]
						}
					]
				}
			]
		})
	);
}

test('the stat variant shows running/total with the proxy host', async ({ page, request }) => {
	await seedBoard(request);
	await page.goto('/');
	const stat = page.locator('.stat');
	await expect(stat).toHaveCount(1);
	await expect(stat).toContainText('2/9');
	await expect(stat).toContainText('127.0.0.1');
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('states and the stat follow the language', async ({ page, request }) => {
		await seedBoard(request);
		await page.goto('/');
		const rows = page.locator('[data-view="status"]').getByRole('listitem');
		await expect(rows).toHaveCount(9);
		await expect(rows.nth(0)).toContainText('En marcha');
		await expect(rows.nth(4)).toContainText('Detenido');
		const stat = page.locator('.stat');
		await expect(stat).toContainText('2/9');
		await expect(stat).toContainText('127.0.0.1');
	});
});
