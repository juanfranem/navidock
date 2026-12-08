import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Sonarr integration against the real server (M5d): the Sonarr
// API is served by a local server this file starts, never the network. It
// answers only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b';
const testdata = path.join(import.meta.dirname, '../../internal/integration/sonarr/testdata');
const bodies: Record<string, Buffer> = {
	'/sonarr/api/v3/system/status': readFileSync(path.join(testdata, 'system-status.json')),
	'/sonarr/api/v3/health': readFileSync(path.join(testdata, 'health.json')),
	'/sonarr/api/v3/queue': readFileSync(path.join(testdata, 'queue.json')),
	'/sonarr/api/v3/calendar': readFileSync(path.join(testdata, 'calendar.json'))
};

let sonarr: http.Server;
let base: string;
let seen: { method: string; path: string; key: string | undefined }[] = [];

test.beforeAll(async () => {
	sonarr = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const key = req.headers['x-api-key'] as string | undefined;
		seen.push({ method: req.method ?? '', path: url.pathname, key });
		if (key !== KEY) {
			res.writeHead(401).end();
			return;
		}
		const body = bodies[url.pathname];
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => sonarr.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(sonarr.address() as AddressInfo).port}/sonarr`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => sonarr.close(() => resolve()));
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
				sections: [{ id: 'sMedia', title: 'Media', span: 3, cards }]
			}
		]
	});
}

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(request, board());
});

function expectOnlyKeyedGets() {
	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', key: KEY });
		expect(r.path).toMatch(/^\/sonarr\/api\/v3\//);
	}
}

test('a Sonarr connection and a queue card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Sonarr server' });
	await expect(form).toContainText('Settings → General → Security → API Key');
	await form.getByLabel('Name', { exact: true }).fill('Shows');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Sonarr server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
	await expect(kinds.getByRole('button', { name: 'Sonarr: calendar' })).toBeVisible();
	await expect(kinds.getByRole('button', { name: 'Sonarr: health' })).toBeVisible();
	await kinds.getByRole('button', { name: 'Sonarr: queue' }).click();
	const card = page.getByRole('dialog', { name: 'New card: Sonarr: queue' });
	await expect(card.getByLabel('Sonarr server')).toHaveValue(/.+/);
	await expect(card.getByLabel('Items shown')).toHaveValue('10');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	expect(JSON.parse(text)).toMatchObject({ connections: [{ integration: 'sonarr' }] });

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('Sonarr: queue');
	await expect(view.getByRole('listitem')).toHaveCount(5);
	await expect(view.getByRole('link', { name: 'Harbor Lights · S02E05' })).toHaveAttribute(
		'href',
		`${base}/series/harbor-lights`
	);
	await expect(view).toContainText('The Fog Bell');
	await expect(
		view.getByRole('progressbar', { name: 'Progress of Harbor Lights · S02E05' })
	).toHaveAttribute('value', '42');
	await expect(view.getByRole('img', { name: 'In progress' })).toHaveCount(1);
	await expect(view.getByRole('img', { name: 'Paused' })).toHaveCount(1);
	await expect(view.getByRole('img', { name: 'Queued' })).toHaveCount(1);
	await expect(view.getByRole('img', { name: 'Warning' })).toHaveCount(1);
	await expect(view.getByRole('img', { name: 'Error' })).toHaveCount(1);
	// The release title stays when Sonarr does not know the series; a bad
	// slug gives no link.
	await expect(view).toContainText('Mystery.Release.720p');
	await expect(view.getByRole('link', { name: 'Glass Orchard · S10E12' })).toHaveCount(0);
	await expect(view.getByText('Glass Orchard · S10E12')).toBeVisible();

	expectOnlyKeyedGets();
	expect(seen.map((r) => r.path)).toContain('/sonarr/api/v3/system/status');
});

const cards = (types: string[]) =>
	types.map((type, i) => ({ id: `c${i}`, type, w: 2, h: 3, options: { connection: 'cShows' } }));
const shows = [{ id: 'cShows', integration: 'sonarr', name: 'Shows', options: { url: '' } }];

async function seedCards(request: Parameters<typeof seed>[0], types: string[]) {
	shows[0].options.url = base;
	await seed(request, board(cards(types), shows));
	const put = await request.put('/api/connections/cShows/secret', { data: { value: KEY } });
	expect(put.ok()).toBe(true);
}

test('calendar and health cards (levels are drawn and named)', async ({ page, request }) => {
	await seedCards(request, ['sonarr.calendar', 'sonarr.health']);
	await page.goto('/');

	const views = page.locator('[data-view="list"]');
	await expect(views).toHaveCount(2);

	const calendar = views.nth(0);
	await expect(calendar.getByRole('heading')).toHaveText('Sonarr: calendar');
	const episodes = calendar.getByRole('listitem');
	// Sorted by air time; the episode with no air time is left out.
	await expect(episodes).toHaveCount(4);
	await expect(episodes.nth(0)).toContainText('Harbor Lights');
	await expect(episodes.nth(0)).toContainText('S02E06 · Low Tide');
	await expect(episodes.nth(1)).toContainText('Paper Planets');
	await expect(episodes.nth(2)).toContainText('Behind the Waves');
	await expect(episodes.nth(3)).toContainText('Glass Orchard');
	await expect(calendar.getByRole('link', { name: 'Paper Planets' })).toHaveAttribute(
		'href',
		`${base}/series/paper-planets`
	);
	await expect(calendar.locator('time')).toHaveCount(4);

	const health = views.nth(1);
	await expect(health.getByRole('heading')).toHaveText('Sonarr: health');
	const checks = health.getByRole('listitem');
	await expect(checks).toHaveCount(4);
	await expect(checks.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(checks.nth(1).getByRole('img', { name: 'Notice' })).toBeVisible();
	await expect(checks.nth(2).getByRole('img', { name: 'Error' })).toBeVisible();
	// An unknown check type has no level marker; javascript: is never a link.
	await expect(checks.nth(3).getByRole('img')).toHaveCount(0);
	await expect(checks.nth(3).getByRole('link')).toHaveCount(0);
	await expect(checks.nth(0).getByRole('link')).toHaveAttribute(
		'href',
		'https://wiki.servarr.com/sonarr/system#indexers-are-unavailable-due-to-failures'
	);
	// The ok result is not listed.
	await expect(health).not.toContainText('Root folders are fine');

	expectOnlyKeyedGets();
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('card names and levels follow the language', async ({ page, request }) => {
		await seedCards(request, ['sonarr.health', 'sonarr.queue']);
		await page.goto('/');
		const health = page.locator('[data-view="list"]');
		await expect(health.getByRole('heading')).toHaveText('Sonarr: estado');
		await expect(health.getByRole('img', { name: 'Aviso', exact: true })).toHaveCount(1);
		await expect(health.getByRole('img', { name: 'Información', exact: true })).toHaveCount(1);
		await expect(health.getByRole('img', { name: 'Error' })).toHaveCount(1);
		const queue = page.locator('[data-view="progress"]');
		await expect(queue.getByRole('heading')).toHaveText('Sonarr: cola');
		await expect(queue.getByRole('img', { name: 'En pausa' })).toHaveCount(1);
	});
});
