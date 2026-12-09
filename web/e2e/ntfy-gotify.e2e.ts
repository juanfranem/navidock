import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The ntfy and Gotify cards against the real server (M19g): both APIs are
// served by a local server this file starts, never the network. ntfy's token
// must arrive as `Authorization: Bearer`, Gotify's as `X-Gotify-Key`, neither
// in a URL.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const NTFY_TOKEN = 'tk_e2efictionaltoken0123456789';
const GOTIFY_TOKEN = 'CE2EfictionalToken01';
const read = (integration: string, name: string) =>
	readFileSync(
		path.join(import.meta.dirname, '../../internal/integration', integration, 'testdata', name)
	);
const ntfyMessages = read('ntfy', 'messages.ndjson');
const gotifyMessages = read('gotify', 'messages.json');
const gotifyApps = read('gotify', 'applications.json');

let server: http.Server;
let base: string;
let seen: { path: string; search: string; auth?: string | string[]; key?: string | string[] }[] =
	[];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const auth = req.headers['authorization'];
		const key = req.headers['x-gotify-key'];
		seen.push({ path: url.pathname, search: url.search, auth, key });
		let body: Buffer | undefined;
		if (url.pathname === '/ntfy/homelab/json' && req.method === 'GET') {
			if (auth !== `Bearer ${NTFY_TOKEN}`) {
				res.writeHead(401).end();
				return;
			}
			body = ntfyMessages;
		} else if (url.pathname.startsWith('/gotify/') && req.method === 'GET') {
			if (key !== GOTIFY_TOKEN) {
				res.writeHead(401).end();
				return;
			}
			if (url.pathname === '/gotify/message') body = gotifyMessages;
			if (url.pathname === '/gotify/application') body = gotifyApps;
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
					sections: [{ id: 'sMon', title: 'Notifications', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('ntfy and Gotify cards list messages as plain text', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });

	const addConnection = async (
		service: string,
		name: string,
		url: string,
		token: RegExp,
		value: string
	) => {
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: service });
		await form.getByLabel('Name', { exact: true }).fill(name);
		await form.getByLabel('Server address').fill(url);
		await form.getByLabel(token).fill(value);
		await form.getByRole('button', { name: 'Apply' }).click();
	};
	await addConnection('ntfy server', 'Alerts', `${base}/ntfy`, /^Access token/, NTFY_TOKEN);
	await addConnection('Gotify server', 'Push', `${base}/gotify`, /^Client token/, GOTIFY_TOKEN);
	await list.getByRole('button', { name: 'Close' }).click();

	const addCard = async (name: string, connection: string, topic?: string) => {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name, exact: true })
			.click();
		const dialog = page.getByRole('dialog', { name: `New card: ${name}` });
		await expect(dialog).toContainText(connection);
		if (topic) await dialog.getByLabel('Topic').fill(topic);
		await dialog.getByRole('button', { name: 'Apply' }).click();
	};
	await addCard('ntfy: messages', 'Alerts', 'homelab');
	await addCard('Gotify: messages', 'Push');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const cards = page.locator('[data-view="list"]');
	await expect(cards).toHaveCount(2);
	await expect(cards.nth(0)).toContainText('UPS on battery');
	await expect(cards.nth(0)).toContainText('Backup finished');
	// Markup in a message stays text and no element or link is created from it.
	await expect(cards.nth(0)).toContainText('Disk <b>sdb</b> temperature high');
	await expect(cards.nth(1)).toContainText('Watchtower');
	// The text of a titled message is the row's tooltip, as plain text.
	await expect(
		cards.nth(1).getByTitle('Container <script>alert(1)</script> restarted')
	).toHaveCount(1);
	await expect(cards.nth(1)).toContainText('TrueNAS');
	await expect(page.locator('[data-view="list"] b, [data-view="list"] script')).toHaveCount(0);
	await expect(page.locator('[data-view="list"] a')).toHaveCount(0);

	// The tokens are stored for the connections, not in the document or a URL.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(NTFY_TOKEN);
	expect(text).not.toContain(GOTIFY_TOKEN);
	expect(seen.some((r) => r.auth === `Bearer ${NTFY_TOKEN}`)).toBe(true);
	expect(seen.some((r) => r.key === GOTIFY_TOKEN)).toBe(true);
	for (const r of seen) {
		expect(r.path + r.search).not.toContain(NTFY_TOKEN);
		expect(r.path + r.search).not.toContain(GOTIFY_TOKEN);
	}
});
