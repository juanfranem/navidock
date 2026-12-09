import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Gatus and Healthchecks cards against the real server (M19e1): both APIs
// are served by a local server this file starts, never the network. Gatus'
// token must arrive as `Authorization: Bearer`, Healthchecks' key as
// `X-Api-Key`, neither in a URL.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const GATUS_TOKEN = 'e2e-fictional-gatus-token-0123';
const HC_KEY = 'e2eFictionalReadOnlyKey0123456789';
const read = (integration: string, name: string) =>
	readFileSync(
		path.join(import.meta.dirname, '../../internal/integration', integration, 'testdata', name)
	);
const gatusStatuses = read('gatus', 'statuses.json');
const hcChecks = read('healthchecks', 'checks.json');

let server: http.Server;
let base: string;
let seen: { path: string; search: string; auth?: string | string[]; key?: string | string[] }[] =
	[];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const auth = req.headers['authorization'];
		const key = req.headers['x-api-key'];
		seen.push({ path: url.pathname, search: url.search, auth, key });
		let body: Buffer | undefined;
		if (url.pathname === '/gatus/api/v1/endpoints/statuses' && req.method === 'GET') {
			if (auth !== `Bearer ${GATUS_TOKEN}`) {
				res.writeHead(401).end();
				return;
			}
			body = gatusStatuses;
		} else if (url.pathname === '/hc/api/v3/checks/' && req.method === 'GET') {
			if (key !== HC_KEY) {
				res.writeHead(401).end();
				return;
			}
			body = hcChecks;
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
					sections: [{ id: 'sMon', title: 'Monitoring', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('Gatus and Healthchecks cards show states as plain text', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });

	const addConnection = async (
		service: string,
		name: string,
		url: string,
		secret: RegExp,
		value: string
	) => {
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: service });
		await form.getByLabel('Name', { exact: true }).fill(name);
		await form.getByLabel('Server address').fill(url);
		await form.getByLabel(secret).fill(value);
		await form.getByRole('button', { name: 'Apply' }).click();
	};
	await addConnection('Gatus server', 'Status', `${base}/gatus`, /^Access token/, GATUS_TOKEN);
	await addConnection('Healthchecks project', 'Jobs', `${base}/hc`, /^API key/, HC_KEY);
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
	await addCard('Gatus: endpoints', 'Status');
	await addCard('Healthchecks: checks', 'Jobs');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const cards = page.locator('[data-view="status"]');
	await expect(cards).toHaveCount(2);
	await expect(cards.nth(0)).toContainText('core/Web');
	await expect(cards.nth(0)).toContainText('core/DNS');
	await expect(cards.nth(1)).toContainText('Backup');
	await expect(cards.nth(1)).toContainText('Cert renewal');
	// Markup in a name stays text and no element is created from it.
	await expect(cards.nth(0)).toContainText('<b>Blog</b>');
	await expect(cards.nth(1)).toContainText('Nightly <i>sync</i>');
	await expect(page.locator('[data-view="status"] b, [data-view="status"] i')).toHaveCount(0);

	// The secrets are stored for the connections, not in the document or a URL.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(GATUS_TOKEN);
	expect(text).not.toContain(HC_KEY);
	expect(seen.some((r) => r.auth === `Bearer ${GATUS_TOKEN}`)).toBe(true);
	expect(seen.some((r) => r.key === HC_KEY)).toBe(true);
	for (const r of seen) {
		expect(r.path + r.search).not.toContain(GATUS_TOKEN);
		expect(r.path + r.search).not.toContain(HC_KEY);
	}
});
