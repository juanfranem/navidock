import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The NUT (PeaNUT) UPS card against the real server (M19d1): PeaNUT is a local
// server this file starts, never the network. Its Basic credentials must
// arrive as an Authorization header and nowhere else.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const USER_NAME = 'e2e-ana';
const PASSWORD = 'e2e-fictional-peanut-password';
const BASIC = `Basic ${Buffer.from(`${USER_NAME}:${PASSWORD}`).toString('base64')}`;
const read = (name: string) =>
	readFileSync(path.join(import.meta.dirname, '../../internal/integration/peanut/testdata', name));
const devices = read('devices-online.json');

let server: http.Server;
let base: string;
let seen: { path: string; search: string; auth?: string }[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ path: url.pathname, search: url.search, auth: req.headers['authorization'] });
		if (req.headers['authorization'] !== BASIC) {
			res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="PeaNUT"' }).end();
			return;
		}
		if (url.pathname === '/api/v1/devices' && req.method === 'GET') {
			res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
			res.end(devices);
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
			connections: [],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sSrv', title: 'Servers', span: 3, cards: [] }]
				}
			]
		})
	);
});

test('a PeaNUT connection and a UPS card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'PeaNUT server' });
	await form.getByLabel('Name', { exact: true }).fill('UPS server');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('User name').fill(USER_NAME);
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('UPS server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'NUT (PeaNUT): UPS' })
		.click();
	const dialog = page.getByRole('dialog', { name: 'New card: NUT (PeaNUT): UPS' });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
	// A second card in the stat style shows the runtime and the status words.
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'NUT (PeaNUT): UPS' })
		.click();
	const second = page.getByRole('dialog', { name: 'New card: NUT (PeaNUT): UPS' });
	await second.getByLabel('Style').selectOption('stat');
	await second.getByRole('button', { name: 'Apply' }).click();
	await expect(second).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration: 'peanut' }] });

	const view = page.locator('[data-view="gauge"]').first();
	await expect(view.getByRole('meter', { name: 'Battery' })).toHaveAttribute(
		'aria-valuenow',
		'100'
	);
	await expect(view.getByRole('meter', { name: 'Load' })).toHaveAttribute('aria-valuenow', '25');
	await expect(page.locator('.stat .value')).toHaveText('30');
	await expect(page.locator('.stat .unit')).toHaveText('min');
	await expect(page.locator('.stat')).toContainText('Online, Charging');

	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.auth).toBe(BASIC);
		expect(r.path + r.search).not.toContain(PASSWORD);
	}
});
