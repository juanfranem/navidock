import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Locator } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Scrutiny and What's Up Docker cards against the real server (M19e2):
// both APIs are served by a local server this file starts, never the network.
// The WUD fake wants HTTP Basic, as WUD with Basic authentication on.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const USER = 'navi';
const PASSWORD = 'e2e-fictional-password';
const BASIC = 'Basic ' + Buffer.from(`${USER}:${PASSWORD}`).toString('base64');
const read = (integration: string, name: string) =>
	readFileSync(
		path.join(import.meta.dirname, '../../internal/integration', integration, 'testdata', name)
	);
const summary = read('scrutiny', 'summary.json');
const containers = read('wud', 'containers.json');

let server: http.Server;
let base: string;
let seen: { path: string; auth?: string }[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ path: url.pathname, auth: req.headers.authorization });
		let body: Buffer | undefined;
		if (url.pathname === '/scrutiny/api/summary' && req.method === 'GET') body = summary;
		if (url.pathname === '/wud/api/containers' && req.method === 'GET') {
			if (req.headers.authorization !== BASIC) {
				res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="wud"' }).end();
				return;
			}
			body = containers;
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
					sections: [{ id: 'sSrv', title: 'Server', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('Scrutiny shows disk health and WUD the containers with an update', async ({
	page,
	request
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });

	const addConnection = async (
		service: string,
		name: string,
		url: string,
		fill?: (form: Locator) => Promise<void>
	) => {
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: service });
		await form.getByLabel('Name', { exact: true }).fill(name);
		await form.getByLabel('Server address').fill(url);
		await fill?.(form);
		await form.getByRole('button', { name: 'Apply' }).click();
	};
	await addConnection('Scrutiny server', 'Disks', `${base}/scrutiny`);
	await addConnection("What's Up Docker server", 'Updates', `${base}/wud`, async (form) => {
		await form.getByLabel('User name').fill(USER);
		await form.getByLabel('Password').fill(PASSWORD);
	});
	await list.getByRole('button', { name: 'Close' }).click();

	const addCard = async (name: string, connection: string) => {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name, exact: true })
			.click();
		const dialog = page.getByRole('dialog', { name: `New card: ${name}` });
		await expect(dialog).toContainText(connection);
		await dialog.getByRole('button', { name: 'Apply' }).click();
	};
	await addCard('Scrutiny: disks', 'Disks');
	await addCard("What's Up Docker: updates", 'Updates');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const disks = page.locator('[data-view="status"]').filter({ hasText: 'Parity (sda)' });
	await expect(disks).toContainText('ExampleDrive 4TB (sdb)');
	await expect(disks).toContainText('Sample SSD 500GB (nvme0n1)');
	await expect(disks.locator('.state[data-state="error"]')).toHaveCount(2);
	await expect(disks.locator('.state[data-state="warning"]')).toHaveCount(1);

	const updates = page.locator('[data-view="list"]').filter({ hasText: 'Home Assistant' });
	await expect(updates).toContainText('nginx');
	await expect(updates).toContainText('2024.1.0 → 2024.2.1');
	await expect(updates).toContainText('1.24.0 → 1.25.3');
	// Containers with no update are not listed, and no link is made from WUD's data.
	await expect(updates).not.toContainText('redis');
	await expect(updates.locator('a')).toHaveCount(0);

	// The password is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(seen.some((r) => r.path === '/wud/api/containers' && r.auth === BASIC)).toBe(true);
	expect(seen.filter((r) => r.path.startsWith('/scrutiny')).every((r) => !r.auth)).toBe(true);
});
