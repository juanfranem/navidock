import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Deluge integration (M19b) against a local fake Web UI, never
// the network. Deluge signs in with POST /json auth.login (password only) and
// answers 200 to everything, a refusal being "result": false.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const PASSWORD = 'correct-horse-battery';
const SESSION = 'e2e-session-id';
const update = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/deluge/testdata/update_ui.json')
);

let deluge: http.Server;
let base: string;
let seen: { cookie: string | undefined; method: string }[] = [];
let logins: string[] = [];

test.beforeAll(async () => {
	deluge = http.createServer((req, res) => {
		let data = '';
		req.on('data', (c) => (data += c));
		req.on('end', () => {
			let call: { method?: string; params?: unknown[] } = {};
			try {
				call = JSON.parse(data) as typeof call;
			} catch {
				// not JSON
			}
			const method = call.method ?? '';
			seen.push({ cookie: req.headers.cookie, method });
			res.setHeader('Content-Type', 'application/json');
			if (req.url !== '/json' || req.method !== 'POST') {
				res.writeHead(404).end();
			} else if (method === 'auth.login') {
				logins.push(data);
				if (call.params?.length === 1 && call.params[0] === PASSWORD) {
					res.setHeader('Set-Cookie', `_session_id=${SESSION}; Path=/`);
					res.end('{"id":1,"result":true,"error":null}');
				} else {
					res.end('{"id":1,"result":false,"error":null}');
				}
			} else if (req.headers.cookie !== `_session_id=${SESSION}`) {
				res.end('{"id":1,"result":null,"error":{"message":"Not authenticated","code":1}}');
			} else if (method === 'web.update_ui') {
				res.end(update);
			} else {
				res.writeHead(405).end();
			}
		});
	});
	await new Promise<void>((resolve) => deluge.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(deluge.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => deluge.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	seen = [];
	logins = [];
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

test('a Deluge connection and a torrents card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Deluge server' });
	await form.getByLabel('Name', { exact: true }).fill('Deluge server');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Deluge server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Deluge: torrents' })
		.click();
	const dialog = page.getByRole('dialog', { name: 'New card: Deluge: torrents' });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration: 'deluge' }] });

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('Deluge: torrents');
	await expect(view.getByRole('listitem')).toHaveCount(6);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of Example.Linux.ISO' })
	).toHaveAttribute('value', '42');
	await expect(view).toContainText('Ends in');
	await expect(view).not.toContainText('Seeding.Torrent');
	for (const r of seen) {
		expect(r.method).toMatch(/^(auth\.login|web\.update_ui)$/);
		if (r.method === 'web.update_ui') expect(r.cookie).toBe(`_session_id=${SESSION}`);
	}
	for (const body of logins) {
		expect(JSON.parse(body)).toEqual({ id: '1', method: 'auth.login', params: [PASSWORD] });
	}
});
