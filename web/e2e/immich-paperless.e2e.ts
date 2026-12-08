import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Immich and Paperless-ngx integrations against the real server
// (M14g1): both APIs are served by local servers this file starts, never the
// network. They answer only GET requests that carry the credential the host
// injects (`x-api-key` for Immich, `Authorization: Token …` for Paperless).

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const IMMICH_KEY = 'immich-key-0123456789abcdef';
const PAPERLESS_TOKEN = '0123456789abcdef0123456789abcdef01234567';
const integrations = path.join(import.meta.dirname, '../../internal/integration');
const fixture = (app: string, name: string) =>
	readFileSync(path.join(integrations, app, 'testdata', name));

type Seen = { method: string; path: string };
let servers: http.Server[] = [];
let immich: string;
let paperless: string;
let seen: Seen[] = [];

async function start(
	prefix: string,
	authorized: (req: http.IncomingMessage) => boolean,
	routes: Record<string, () => Buffer>
): Promise<string> {
	const server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname });
		if (!authorized(req)) {
			res.writeHead(401).end();
			return;
		}
		const body = routes[url.pathname];
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body());
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	servers.push(server);
	return `http://127.0.0.1:${(server.address() as AddressInfo).port}${prefix}`;
}

test.beforeAll(async () => {
	servers = [];
	immich = await start('/photos', (r) => r.headers['x-api-key'] === IMMICH_KEY, {
		'/photos/api/server/about': () => fixture('immich', 'server-about.json'),
		'/photos/api/server/statistics': () => fixture('immich', 'server-statistics.json'),
		'/photos/api/server/storage': () => fixture('immich', 'server-storage.json')
	});
	paperless = await start('/docs', (r) => r.headers.authorization === `Token ${PAPERLESS_TOKEN}`, {
		'/docs/api/statistics/': () => fixture('paperless', 'statistics.json'),
		'/docs/api/documents/': () => fixture('paperless', 'documents.json')
	});
});

test.afterAll(async () => {
	await Promise.all(servers.map((s) => new Promise<void>((resolve) => s.close(() => resolve()))));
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
					sections: [{ id: 'sMain', title: 'Main', span: 3, cards: [] }]
				}
			]
		})
	);
});

const apps = [
	{
		service: 'Immich server',
		name: 'Photos',
		url: () => immich,
		secretLabel: 'API key',
		secret: IMMICH_KEY,
		cards: ['Immich: library', 'Immich: disk']
	},
	{
		service: 'Paperless-ngx server',
		name: 'Documents',
		url: () => paperless,
		secretLabel: 'API token',
		secret: PAPERLESS_TOKEN,
		cards: ['Paperless-ngx: library', 'Paperless-ngx: recent']
	}
];

test('Immich and Paperless-ngx connections and cards', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });

	for (const app of apps) {
		await toolbar.getByRole('button', { name: 'Connections' }).click();
		const list = page.getByRole('dialog', { name: 'Connections' });
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: app.service });
		await form.getByLabel('Name', { exact: true }).fill(app.name);
		await form.getByLabel('Server address').fill(`${app.url()}/`);
		await form.getByLabel(app.secretLabel).fill(app.secret);
		await form.getByRole('button', { name: 'Test' }).click();
		await expect(form).toContainText('Connection works');
		await form.getByRole('button', { name: 'Apply' }).click();
		await expect(list.getByTestId('connection').filter({ hasText: app.service })).toHaveCount(1);
		await list.getByRole('button', { name: 'Close' }).click();

		for (const name of app.cards) {
			await page.getByRole('button', { name: '+ Add card' }).click();
			await page
				.getByRole('dialog', { name: 'What kind of card?' })
				.getByRole('button', { name })
				.click();
			const card = page.getByRole('dialog', { name: `New card: ${name}` });
			await expect(card.getByLabel(app.service)).toHaveValue(/.+/);
			await card.getByRole('button', { name: 'Apply' }).click();
			await expect(card).toHaveCount(0);
		}
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The credentials are stored for the connections, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(IMMICH_KEY);
	expect(text).not.toContain(PAPERLESS_TOKEN);

	const counts = page.locator('[data-view="counts"]');
	await expect(counts).toHaveCount(2);
	const library = counts.filter({ has: page.getByRole('heading', { name: 'Immich: library' }) });
	await expect(library.getByRole('term')).toHaveText(['Photos', 'Videos', 'Library size (GiB)']);
	await expect(library.getByRole('definition')).toHaveText(['12,345', '321', '1,200']);

	const disk = page.getByTestId('gauge');
	await expect(disk).toHaveAttribute('aria-valuenow', '40');
	await expect(disk).toContainText('819.2');

	const docs = counts.filter({
		has: page.getByRole('heading', { name: 'Paperless-ngx: library' })
	});
	await expect(docs.getByRole('term')).toHaveText([
		'Documents',
		'Inbox',
		'Correspondents',
		'Tags',
		'Document types'
	]);
	await expect(docs.getByRole('definition')).toHaveText(['1,284', '7', '31', '42', '9']);
	await expect(docs.getByRole('link', { name: 'Inbox' })).toHaveAttribute(
		'href',
		`${paperless}/documents?tags__id__all=3`
	);

	const recent = page.locator('[data-view="list"]');
	await expect(recent.getByRole('heading')).toHaveText('Paperless-ngx: recent');
	await expect(recent.getByRole('listitem')).toHaveCount(3);
	await expect(recent.getByRole('link', { name: 'Electricity bill March' })).toHaveAttribute(
		'href',
		`${paperless}/documents/1284/details`
	);

	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.path).toMatch(/^\/(photos|docs)\/api\//);
	}
});
