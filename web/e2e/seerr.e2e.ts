import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Seerr integration (M14c1) against the real server: the API is
// served by a local server this file starts, never the network. It answers
// only GET requests that carry the `X-Api-Key` the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = 'seerr-key-0123456789abcdef0123456789';
const integrations = path.join(import.meta.dirname, '../../internal/integration');
const fixture = (name: string) => readFileSync(path.join(integrations, 'seerr', 'testdata', name));

type Seen = { method: string; path: string; key: string | undefined };
let server: http.Server;
let seerr: string;
let seen: Seen[] = [];

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const key = req.headers['x-api-key'] as string | undefined;
		seen.push({ method: req.method ?? '', path: url.pathname, key });
		if (key !== KEY) {
			res.writeHead(401).end();
			return;
		}
		const api = url.pathname.replace(/^\/requests-app\/api\/v1\//, '');
		let name = '';
		if (api === 'request/count') name = 'count.json';
		else if (api === 'request')
			name =
				url.searchParams.get('filter') === 'all' ? 'requests-all.json' : 'requests-pending.json';
		else if (/^(movie|tv)\/\d+$/.test(api)) name = api.replace('/', '-') + '.json';
		let body: Buffer | undefined;
		try {
			body = name ? fixture(name) : undefined;
		} catch {
			body = undefined;
		}
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	seerr = `http://127.0.0.1:${(server.address() as AddressInfo).port}/requests-app`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => server.close(() => resolve()));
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
				sections: [{ id: 'sMain', title: 'Main', span: 3, cards }]
			}
		]
	});
}

const connection = () => ({
	id: 'cSeerr',
	integration: 'seerr',
	name: 'Requests',
	options: { url: seerr }
});
const cards = (options: Record<string, unknown> = {}) => [
	{ id: 'cCount', type: 'seerr.requests', w: 2, h: 3, options: { connection: 'cSeerr' } },
	{
		id: 'cRecent',
		type: 'seerr.recent',
		w: 2,
		h: 3,
		options: { connection: 'cSeerr', ...options }
	}
];

/** Seeds a board with both cards and the saved key. */
async function seedCards(
	request: Parameters<typeof seed>[0],
	options: Record<string, unknown> = {}
) {
	await seed(request, board(cards(options), [connection()]));
	const put = await request.put('/api/connections/cSeerr/secret', { data: { value: KEY } });
	expect(put.ok()).toBe(true);
}

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(request, board());
});

test.afterEach(() => {
	// Only GET requests, only on the API root, always with the key.
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.path).toMatch(/^\/requests-app\/api\/v1\//);
	}
});

test('add the connection and both cards in the UI', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Seerr server' });
	await form.getByLabel('Name', { exact: true }).fill('Requests');
	await form.getByLabel('Server address').fill(`${seerr}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection').filter({ hasText: 'Seerr server' })).toHaveCount(1);
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['Seerr: requests', 'Seerr: recent requests']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		const card = page.getByRole('dialog', { name: `New card: ${name}` });
		await expect(card.getByLabel('Seerr server')).toHaveValue(/.+/);
		await card.getByRole('button', { name: 'Apply' }).click();
		await expect(card).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	expect(await (await request.get('/api/config')).text()).not.toContain(KEY);

	// The counts card is one row tall by default: the pending requests only.
	await expect(page.getByText('Seerr: requests')).toBeVisible();
	await expect(page.getByText('4', { exact: true })).toBeVisible();
	const recent = page.locator('[data-view="list"]');
	await expect(recent.getByRole('listitem')).toHaveCount(3);
	expect(seen.length).toBeGreaterThan(0);
	expect(seen.every((r) => r.key === KEY)).toBe(true);
});

test('counts and the recent list, without user names by default', async ({ page, request }) => {
	await seedCards(request);
	await page.goto('/');
	const counts = page.locator('[data-view="counts"]');
	await expect(counts.getByRole('term')).toHaveText([
		'Pending',
		'Approved',
		'Processing',
		'Available',
		'Declined'
	]);
	await expect(counts.getByRole('definition')).toHaveText(['4', '31', '6', '13', '3']);
	await expect(counts.getByRole('link', { name: 'Pending' })).toHaveAttribute(
		'href',
		`${seerr}/requests?filter=pending`
	);

	const recent = page.locator('[data-view="list"]');
	await expect(recent.getByRole('heading')).toHaveText('Seerr: recent requests');
	await expect(recent.getByRole('listitem')).toHaveCount(3);
	await expect(recent.getByRole('link', { name: 'Harbor Lights' })).toHaveAttribute(
		'href',
		`${seerr}/tv/2001`
	);
	await expect(recent.getByRole('listitem').nth(1)).toContainText('2021 · 4K');
	await expect(recent).not.toContainText('Example');
	expect(seen.filter((r) => r.path.endsWith('/api/v1/request')).length).toBeGreaterThan(0);
});

test('with the option on, the list names who asked', async ({ page, request }) => {
	await seedCards(request, { showUsers: true, filter: 'all', limit: 10 });
	await page.goto('/');
	const recent = page.locator('[data-view="list"]');
	await expect(recent.getByRole('listitem')).toHaveCount(4);
	// The list view shows the summary as the tooltip of the title.
	await expect(recent.getByRole('link', { name: 'Paper Cities' })).toHaveAttribute(
		'title',
		'Bob Example'
	);
	await expect(recent.getByRole('link', { name: 'Salt and Static' })).toHaveAttribute(
		'title',
		'Alice Example'
	);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the cards follow the language', async ({ page, request }) => {
		await seedCards(request);
		await page.goto('/');
		const counts = page.locator('[data-view="counts"]');
		await expect(counts.getByRole('heading')).toHaveText('Seerr: peticiones');
		await expect(counts.getByRole('term')).toHaveText([
			'Pendientes',
			'Aprobadas',
			'En proceso',
			'Disponibles',
			'Rechazadas'
		]);
		const recent = page.locator('[data-view="list"]');
		await expect(recent.getByRole('heading')).toHaveText('Seerr: peticiones recientes');
		await expect(recent.getByRole('listitem')).toHaveCount(3);
	});
});
