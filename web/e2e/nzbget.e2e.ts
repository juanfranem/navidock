import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in NZBGet integration (M19b) against a local fake server, never
// the network. NZBGet asks for HTTP Basic on POST /jsonrpc.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER_NAME = 'ana';
const PASSWORD = 'correct-horse-battery';
const dir = path.join(import.meta.dirname, '../../internal/integration/nzbget/testdata');
const status = readFileSync(path.join(dir, 'status.json'));
const groups = readFileSync(path.join(dir, 'listgroups.json'));
const BASIC = 'Basic ' + Buffer.from(`${USER_NAME}:${PASSWORD}`).toString('base64');

let nzb: http.Server;
let base: string;
let seen: { auth: string | undefined; method: string }[] = [];

test.beforeAll(async () => {
	nzb = http.createServer((req, res) => {
		let data = '';
		req.on('data', (c) => (data += c));
		req.on('end', () => {
			let method = '';
			try {
				method = (JSON.parse(data) as { method: string }).method;
			} catch {
				// not JSON
			}
			seen.push({ auth: req.headers.authorization, method });
			if (req.url !== '/jsonrpc' || req.method !== 'POST') {
				res.writeHead(404).end();
			} else if (req.headers.authorization !== BASIC) {
				res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="NZBGet"' }).end();
			} else if (method === 'status' || method === 'listgroups') {
				res.writeHead(200, { 'Content-Type': 'application/json' });
				res.end(method === 'status' ? status : groups);
			} else {
				res.writeHead(405).end();
			}
		});
	});
	await new Promise<void>((resolve) => nzb.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(nzb.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => nzb.close(() => resolve()));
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
					sections: [{ id: 'sDl', title: 'Downloads', span: 3, cards: [] }]
				}
			]
		})
	);
});

test('an NZBGet connection and a queue card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'NZBGet server' });
	await form.getByLabel('Name', { exact: true }).fill('NZBGet server');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('User name').fill(USER_NAME);
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('NZBGet server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'NZBGet: queue' })
		.click();
	const dialog = page.getByRole('dialog', { name: 'New card: NZBGet: queue' });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration: 'nzbget' }] });

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('NZBGet: queue');
	await expect(view.getByRole('listitem')).toHaveCount(6);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of Example.Show.S01E01.1080p' })
	).toHaveAttribute('value', '42');
	await expect(view).toContainText('Ends in 1 minute');
	await expect(view).not.toContainText('Finished.Release');
	for (const r of seen) {
		expect(r.method).toMatch(/^(status|listgroups)$/);
		expect(r.auth).toBe(BASIC);
	}
});
