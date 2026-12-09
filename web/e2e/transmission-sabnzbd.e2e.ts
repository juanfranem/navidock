import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Transmission and SABnzbd integrations (M14a2) against local
// fake servers, never the network. Transmission asks for HTTP Basic and the
// session id handshake; SABnzbd for an API key.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER_NAME = 'ana';
const PASSWORD = 'correct-horse-battery';
const API_KEY = '0123456789abcdef0123456789abcdef';
const TOKEN = 'e2e-session-id-0123456789';
const dir = path.join(import.meta.dirname, '../../internal/integration');
const torrents = readFileSync(path.join(dir, 'transmission/testdata/torrent-get.json'));
const session = readFileSync(path.join(dir, 'transmission/testdata/session-get.json'));
const queue = readFileSync(path.join(dir, 'sabnzbd/testdata/queue.json'));

let tr: http.Server;
let sab: http.Server;
let trBase: string;
let sabBase: string;
let trSeen: { auth: string | undefined; method: string }[] = [];
let sabKeys: (string | null)[] = [];

const BASIC = 'Basic ' + Buffer.from(`${USER_NAME}:${PASSWORD}`).toString('base64');

test.beforeAll(async () => {
	tr = http.createServer((req, res) => {
		let data = '';
		req.on('data', (c) => (data += c));
		req.on('end', () => {
			let method = '';
			try {
				method = (JSON.parse(data) as { method: string }).method;
			} catch {
				// not JSON
			}
			trSeen.push({ auth: req.headers.authorization, method });
			if (req.url !== '/transmission/rpc' || req.method !== 'POST') {
				res.writeHead(404).end();
			} else if (req.headers.authorization !== BASIC) {
				res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="Transmission"' }).end();
			} else if (req.headers['x-transmission-session-id'] !== TOKEN) {
				res.writeHead(409, { 'X-Transmission-Session-Id': TOKEN }).end('409: Conflict');
			} else if (method === 'torrent-get' || method === 'session-get') {
				res.writeHead(200, { 'Content-Type': 'application/json' });
				res.end(method === 'torrent-get' ? torrents : session);
			} else {
				res.writeHead(405).end();
			}
		});
	});
	sab = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		sabKeys.push(url.searchParams.get('apikey'));
		res.writeHead(200, { 'Content-Type': 'application/json' });
		if (url.pathname !== '/api' || url.searchParams.get('apikey') !== API_KEY) {
			res.end('{"status": false, "error": "API Key Incorrect"}');
			return;
		}
		res.end(queue);
	});
	await new Promise<void>((resolve) => tr.listen(0, '127.0.0.1', resolve));
	await new Promise<void>((resolve) => sab.listen(0, '127.0.0.1', resolve));
	trBase = `http://127.0.0.1:${(tr.address() as AddressInfo).port}`;
	sabBase = `http://127.0.0.1:${(sab.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => tr.close(() => resolve()));
	await new Promise<void>((resolve) => sab.close(() => resolve()));
});

function board(cards: unknown[] = [], connections: unknown[] = []) {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		connections,
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sDl', title: 'Downloads', span: 3, cards }]
			}
		]
	});
}

test.beforeEach(async ({ request }) => {
	trSeen = [];
	sabKeys = [];
	await seed(request, board());
});

async function addConnection(
	page: import('@playwright/test').Page,
	service: string,
	address: string,
	fill: (form: import('@playwright/test').Locator) => Promise<void>
) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: service });
	await form.getByLabel('Name', { exact: true }).fill(service);
	await form.getByLabel('Server address').fill(address);
	await fill(form);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText(service);
	await list.getByRole('button', { name: 'Close' }).click();
	return toolbar;
}

async function addCard(
	page: import('@playwright/test').Page,
	toolbar: import('@playwright/test').Locator,
	card: string
) {
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: card })
		.click();
	const dialog = page.getByRole('dialog', { name: `New card: ${card}` });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
}

test('a Transmission connection and a torrents card', async ({ page, request }) => {
	const toolbar = await addConnection(page, 'Transmission server', trBase, async (form) => {
		await form.getByLabel('User name').fill(USER_NAME);
		await form.getByLabel('Password').fill(PASSWORD);
		await expect(form).toContainText('The password will be sent unencrypted');
	});
	// The test sent session-get, with the header, after the handshake.
	expect(trSeen.map((r) => r.method)).toEqual(['session-get', 'session-get']);
	await addCard(page, toolbar, 'Transmission: torrents');

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({
		connections: [{ integration: 'transmission' }]
	});

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('Transmission: torrents');
	await expect(view.getByRole('listitem')).toHaveCount(10);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of ubuntu-24.04-desktop-amd64.iso' })
	).toHaveAttribute('value', '42');
	await expect(view.getByRole('img', { name: 'Error' })).toHaveCount(1);
	await expect(view).toContainText('5.0 MiB/s');
	await expect(view).not.toContainText('archlinux-2024.iso');
	for (const r of trSeen) {
		expect(r.method).toMatch(/^(torrent-get|session-get)$/);
		expect(r.auth).toBe(BASIC);
	}
});

test('a SABnzbd connection and a queue card', async ({ page, request }) => {
	const toolbar = await addConnection(page, 'SABnzbd server', sabBase, async (form) => {
		await form.getByLabel('API key').fill(API_KEY);
	});
	await addCard(page, toolbar, 'SABnzbd: queue');

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(API_KEY);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration: 'sabnzbd' }] });

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('SABnzbd: queue');
	await expect(view.getByRole('listitem')).toHaveCount(7);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of Example.Show.S01E01.1080p' })
	).toHaveAttribute('value', '42');
	await expect(view).toContainText('5.0 MiB/s');
	expect(sabKeys.length).toBeGreaterThan(0);
	for (const k of sabKeys) expect(k).toBe(API_KEY);
});
