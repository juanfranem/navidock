import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Prowlarr and Bazarr integrations against the real server
// (M5f): both APIs are served by local servers this file starts, never the
// network. They answer only GET requests that carry the key the host injects
// (`X-Api-Key` for Prowlarr, `X-API-KEY` for Bazarr: the same header).

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d';
const integrations = path.join(import.meta.dirname, '../../internal/integration');
const fixture = (app: string, name: string) =>
	readFileSync(path.join(integrations, app, 'testdata', name));

// Indexer 2 is blocked for another hour, indexer 3's block ended an hour
// ago and indexer 4 is turned off: 3 enabled, 1 failing.
const hour = 3600_000;
const indexerStatus = () =>
	JSON.stringify([
		{ id: 1, indexerId: 2, disabledTill: new Date(Date.now() + hour).toISOString() },
		{ id: 2, indexerId: 3, disabledTill: new Date(Date.now() - hour).toISOString() },
		{ id: 3, indexerId: 4, disabledTill: new Date(Date.now() + hour).toISOString() }
	]);

const routes: Record<string, () => Buffer | string> = {
	'/prowlarr/api/v1/system/status': () => fixture('prowlarr', 'system-status.json'),
	'/prowlarr/api/v1/health': () => fixture('prowlarr', 'health.json'),
	'/prowlarr/api/v1/indexer': () => fixture('prowlarr', 'indexer.json'),
	'/prowlarr/api/v1/indexerstatus': indexerStatus,
	'/bazarr/api/system/status': () => fixture('bazarr', 'system-status.json'),
	'/bazarr/api/system/health': () => fixture('bazarr', 'health.json'),
	'/bazarr/api/badges': () => fixture('bazarr', 'badges.json')
};

type Seen = { method: string; path: string; key: string | undefined };
let servers: http.Server[] = [];
let prowlarr: string;
let bazarr: string;
let seen: Seen[] = [];

async function start(prefix: string): Promise<string> {
	const server = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		const key = req.headers['x-api-key'] as string | undefined;
		seen.push({ method: req.method ?? '', path: url.pathname, key });
		if (key !== KEY) {
			res.writeHead(401).end();
			return;
		}
		const body = url.pathname.startsWith(prefix) ? routes[url.pathname] : undefined;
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
	prowlarr = await start('/prowlarr');
	bazarr = await start('/bazarr');
});

test.afterAll(async () => {
	await Promise.all(servers.map((s) => new Promise<void>((resolve) => s.close(() => resolve()))));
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
		expect(r.path).toMatch(/^\/(prowlarr\/api\/v1|bazarr\/api)\//);
	}
}

const apps = [
	{
		service: 'Prowlarr server',
		name: 'Indexers',
		url: () => prowlarr,
		card: 'Prowlarr: indexers',
		other: 'Prowlarr: health',
		id: 'prowlarr'
	},
	{
		service: 'Bazarr server',
		name: 'Subtitles',
		url: () => bazarr,
		card: 'Bazarr: wanted',
		other: 'Bazarr: health',
		id: 'bazarr'
	}
];

test('Prowlarr and Bazarr connections and counts cards', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });

	for (const app of apps) {
		await toolbar.getByRole('button', { name: 'Connections' }).click();
		const list = page.getByRole('dialog', { name: 'Connections' });
		await list.getByRole('button', { name: '+ Add connection' }).click();
		const form = page.getByRole('dialog', { name: 'New connection' });
		await form.getByLabel('Service').selectOption({ label: app.service });
		await expect(form).toContainText('Settings → General → Security → API Key');
		await form.getByLabel('Name', { exact: true }).fill(app.name);
		await form.getByLabel('Server address').fill(`${app.url()}/`);
		await form.getByLabel('API key').fill(KEY);
		await form.getByRole('button', { name: 'Test' }).click();
		await expect(form).toContainText('Connection works');
		await form.getByRole('button', { name: 'Apply' }).click();
		await expect(list.getByTestId('connection').filter({ hasText: app.service })).toHaveCount(1);
		await list.getByRole('button', { name: 'Close' }).click();

		await page.getByRole('button', { name: '+ Add card' }).click();
		const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(kinds.getByRole('button', { name: app.other })).toBeVisible();
		await kinds.getByRole('button', { name: app.card }).click();
		const card = page.getByRole('dialog', { name: `New card: ${app.card}` });
		await expect(card.getByLabel(app.service)).toHaveValue(/.+/);
		await card.getByRole('button', { name: 'Apply' }).click();
		await expect(card).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The keys are stored for the connections, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	const saved = JSON.parse(text) as { connections: { integration: string }[] };
	expect(saved.connections.map((c) => c.integration)).toEqual(apps.map((a) => a.id));

	const views = page.locator('[data-view="counts"]');
	await expect(views).toHaveCount(2);
	const indexers = views.filter({ has: page.getByRole('heading', { name: 'Prowlarr: indexers' }) });
	await expect(indexers.getByRole('term')).toHaveText(['Enabled', 'Failing']);
	await expect(indexers.getByRole('definition')).toHaveText(['3', '1']);

	const wanted = views.filter({ has: page.getByRole('heading', { name: 'Bazarr: wanted' }) });
	await expect(wanted.getByRole('term')).toHaveText(['Episodes', 'Movies', 'Providers paused']);
	await expect(wanted.getByRole('definition')).toHaveText(['37', '4', '1']);
	await expect(wanted.getByRole('link', { name: 'Episodes' })).toHaveAttribute(
		'href',
		`${bazarr}/wanted/series`
	);
	await expect(wanted.getByRole('link', { name: 'Movies' })).toHaveAttribute(
		'href',
		`${bazarr}/wanted/movies`
	);

	expectOnlyKeyedGets();
	const paths = seen.map((r) => r.path);
	expect(paths).toContain('/prowlarr/api/v1/system/status');
	expect(paths).toContain('/bazarr/api/system/status');
});

const connections = () => [
	{ id: 'cIdx', integration: 'prowlarr', name: 'Indexers', options: { url: prowlarr } },
	{ id: 'cSubs', integration: 'bazarr', name: 'Subtitles', options: { url: bazarr } }
];

async function seedCards(request: Parameters<typeof seed>[0], types: string[]) {
	const cards = types.map((type, i) => ({
		id: `c${i}`,
		type,
		w: 2,
		h: 3,
		options: { connection: type.startsWith('prowlarr') ? 'cIdx' : 'cSubs' }
	}));
	await seed(request, board(cards, connections()));
	for (const id of ['cIdx', 'cSubs']) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value: KEY } });
		expect(put.ok()).toBe(true);
	}
}

test('health cards with level markers', async ({ page, request }) => {
	await seedCards(request, ['prowlarr.health', 'bazarr.health']);
	await page.goto('/');

	const views = page.locator('[data-view="list"]');
	await expect(views).toHaveCount(2);

	const prowlarrHealth = views.nth(0);
	await expect(prowlarrHealth.getByRole('heading')).toHaveText('Prowlarr: health');
	const checks = prowlarrHealth.getByRole('listitem');
	// The ok result is not listed.
	await expect(checks).toHaveCount(3);
	await expect(checks.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(checks.nth(1).getByRole('img', { name: 'Notice' })).toBeVisible();
	await expect(checks.nth(2).getByRole('img', { name: 'Error' })).toBeVisible();
	await expect(checks.nth(2).getByRole('link')).toHaveAttribute(
		'href',
		'https://wiki.servarr.com/prowlarr/system#applications-are-unavailable-due-to-failures'
	);

	const bazarrHealth = views.nth(1);
	await expect(bazarrHealth.getByRole('heading')).toHaveText('Bazarr: health');
	const issues = bazarrHealth.getByRole('listitem');
	// The empty issue is left out; Bazarr's issues are warnings.
	await expect(issues).toHaveCount(2);
	await expect(bazarrHealth.getByRole('img', { name: 'Warning' })).toHaveCount(2);
	await expect(issues.nth(0)).toContainText('/media/tv');
	await expect(issues.nth(1)).toContainText('Harbor Lights has no languages profile.');

	expectOnlyKeyedGets();
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('card names and count labels follow the language', async ({ page, request }) => {
		await seedCards(request, ['prowlarr.indexers', 'bazarr.wanted', 'bazarr.health']);
		await page.goto('/');
		const views = page.locator('[data-view="counts"]');
		await expect(views.nth(0).getByRole('heading')).toHaveText('Prowlarr: indexadores');
		await expect(views.nth(0).getByRole('term')).toHaveText(['Activados', 'Con fallos']);
		await expect(views.nth(1).getByRole('heading')).toHaveText('Bazarr: pendientes');
		await expect(views.nth(1).getByRole('term')).toHaveText([
			'Episodios',
			'Películas',
			'Proveedores en pausa'
		]);
		const health = page.locator('[data-view="list"]');
		await expect(health.getByRole('heading')).toHaveText('Bazarr: estado');
		await expect(health.getByRole('img', { name: 'Aviso', exact: true })).toHaveCount(2);
	});
});
