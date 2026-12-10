import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Traefik cards against the real server (M19f4): the API is a local
// server this file starts, never the network. It answers only GET requests
// that carry the HTTP Basic header the host builds from the saved password.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1000 } });

const USER = 'admin';
const PASSWORD = 'e2e-traefik-pass-0123456789';
const BASIC = `Basic ${Buffer.from(`${USER}:${PASSWORD}`).toString('base64')}`;
const testdata = path.join(import.meta.dirname, '../../internal/integration/traefik/testdata');
const fixture = (name: string) => readFileSync(path.join(testdata, name), 'utf8');

type Seen = { method: string; path: string; auth: string | undefined };
let api: http.Server;
let base: string;
let seen: Seen[] = [];

test.beforeAll(async () => {
	const routes: Record<string, string> = {
		'/api/overview': fixture('overview.json'),
		'/api/http/routers': fixture('http-routers.json'),
		'/api/http/services': fixture('http-services.json'),
		'/api/tcp/routers': fixture('tcp-routers.json'),
		'/api/udp/services': fixture('udp-services.json')
	};
	api = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const auth = req.headers.authorization;
		seen.push({ method: req.method ?? '', path: url.pathname, auth });
		if (auth !== BASIC) {
			res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="traefik"' }).end('Unauthorized');
			return;
		}
		const body = routes[url.pathname];
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end('404 page not found');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
	await new Promise<void>((resolve) => api.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(api.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => api.close(() => resolve()));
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

test('Traefik: connection with a password tested in the UI, both cards, password kept out of the config', async ({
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
	await form.getByLabel('Service').selectOption({ label: 'Traefik API' });
	await form.getByLabel('Name', { exact: true }).fill('Proxy');
	await form.getByLabel('API address').fill(base);
	await form.getByLabel('User name').fill(USER);
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	for (const name of ['Traefik: overview', 'Traefik: problems']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		await page
			.getByRole('dialog', { name: `New card: ${name}` })
			.getByRole('button', { name: 'Apply' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	await expect(page.locator('[data-view="counts"]')).toContainText('10');
	const rows = page.locator('[data-view="list"]').getByRole('listitem');
	await expect(rows).toHaveCount(7);
	await expect(rows.nth(0)).toContainText('alpha@file');

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(text).toContain('"traefik"');

	expect(seen.length).toBeGreaterThanOrEqual(3);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: BASIC });
		expect(r.path.startsWith('/api/')).toBe(true);
	}
});

for (const [locale, t] of [
	['en-US', { routers: 'Routers', warnings: 'Warnings' }],
	['es-ES', { routers: 'Routers', warnings: 'Avisos' }]
] as const) {
	test.describe(`two cards in ${locale}`, () => {
		test.use({ locale });

		test('overview and problems show their values', async ({ page, request }) => {
			const card = (id: string, type: string, h: number) => ({
				id,
				type,
				w: 2,
				h,
				options: { connection: 'cTraefik' }
			});
			await seed(
				request,
				JSON.stringify({
					version: SCHEMA_VERSION,
					connections: [
						{
							id: 'cTraefik',
							integration: 'traefik',
							name: 'Proxy',
							options: { url: base, username: USER }
						}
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
									cards: [card('tOv', 'traefik.overview', 2), card('tPr', 'traefik.problems', 3)]
								}
							]
						}
					]
				})
			);
			const put = await request.put('/api/connections/cTraefik/secret', {
				data: { value: PASSWORD }
			});
			expect(put.ok()).toBe(true);

			await page.goto('/');
			const counts = page.locator('[data-view="counts"]');
			await expect(counts).toContainText(t.routers);
			await expect(counts).toContainText(t.warnings);
			await expect(counts).toContainText('10');

			const rows = page.locator('[data-view="list"]').getByRole('listitem');
			await expect(rows).toHaveCount(7);
			await expect(rows.nth(0)).toContainText('alpha@file');
			await expect(rows.nth(0)).toHaveAttribute('data-level', 'error');
			await expect(rows.nth(6)).toContainText('wiki@docker');
			await expect(rows.nth(6)).toHaveAttribute('data-level', 'warning');
		});
	});
}
