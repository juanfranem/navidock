import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Beszel card against the real server (M19e1, ADR 0083): a local fake
// PocketBase signs the user in and then serves the systems only to the token
// in the raw `Authorization` header. Never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const EMAIL = 'e2e-user@example.com';
const PASSWORD = 'e2e-fictional-beszel-password';
const TOKEN = 'e2eFictional.beszelSessionToken.0123456789';
const systems = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/beszel/testdata/systems.json')
);

let server: http.Server;
let base: string;
let seen: { path: string; search: string; auth?: string | string[] }[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const auth = req.headers['authorization'];
		seen.push({ path: url.pathname, search: url.search, auth });
		const json = (status: number, body: string | Buffer) => {
			res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8' });
			res.end(body);
		};
		if (url.pathname === '/hub/api/collections/users/auth-with-password' && req.method === 'POST') {
			let raw = '';
			req.on('data', (c: Buffer) => (raw += c.toString()));
			req.on('end', () => {
				const body = JSON.parse(raw || '{}') as { identity?: string; password?: string };
				if (body.identity === EMAIL && body.password === PASSWORD) {
					json(200, JSON.stringify({ token: TOKEN, record: { id: 'u1', email: EMAIL } }));
				} else {
					json(400, '{"status":400,"message":"Failed to authenticate.","data":{}}');
				}
			});
			return;
		}
		if (url.pathname === '/hub/api/collections/systems/records' && req.method === 'GET') {
			if (auth !== TOKEN) {
				json(
					401,
					'{"status":401,"message":"The request requires valid record authorization token."}'
				);
				return;
			}
			json(200, systems);
			return;
		}
		res.writeHead(404).end();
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
					sections: [{ id: 'sMon', title: 'Monitoring', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('Beszel card signs in and shows systems as plain text', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Beszel hub' });
	await form.getByLabel('Name', { exact: true }).fill('Hub');
	await form.getByLabel('Hub address').fill(`${base}/hub`);
	await form.getByLabel('E-mail').fill(EMAIL);
	await form.getByLabel(/^Password/).fill(PASSWORD);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Beszel: systems', exact: true })
		.click();
	const dialog = page.getByRole('dialog', { name: 'New card: Beszel: systems' });
	await expect(dialog).toContainText('Hub');
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const card = page.locator('[data-view="status"]');
	await expect(card).toHaveCount(1);
	await expect(card).toContainText('nas');
	await expect(card).toContainText('router');
	// Markup in a name stays text and no element is created from it.
	await expect(card).toContainText('<b>pi</b>');
	await expect(page.locator('[data-view="status"] b')).toHaveCount(0);

	// The password and token are not in the document or in any URL; the token
	// reached the hub raw in Authorization.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(text).not.toContain(TOKEN);
	expect(seen.some((r) => r.auth === TOKEN)).toBe(true);
	for (const r of seen) {
		expect(r.path + r.search).not.toContain(PASSWORD);
		expect(r.path + r.search).not.toContain(TOKEN);
	}
});
