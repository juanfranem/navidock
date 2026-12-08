import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Radarr and Lidarr integrations against the real server (M5e):
// both APIs are served by local servers this file starts, never the network.
// They answer only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d';
const LANTERNS = '0f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0';
// The fixtures' "now": calendar dates are shifted by (start − ANCHOR) so the
// window the server asks for always holds them, whatever today is.
const ANCHOR = Date.parse('2026-12-08T10:30:00Z');

type App = 'radarr' | 'lidarr';
const api: Record<App, string> = { radarr: 'v3', lidarr: 'v1' };

function fixtures(app: App): Record<string, Buffer> {
	const dir = path.join(import.meta.dirname, `../../internal/integration/${app}/testdata`);
	const root = `/${app}/api/${api[app]}`;
	return Object.fromEntries(
		['system/status', 'health', 'queue', 'calendar'].map((name) => [
			`${root}/${name}`,
			readFileSync(path.join(dir, `${name.replace('/', '-')}.json`))
		])
	);
}

function shift(body: Buffer, start: string | null): Buffer {
	const delta = start ? Date.parse(start) - ANCHOR : 0;
	if (!delta) return body;
	const moved = body
		.toString('utf8')
		.replace(/"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)"/g, (_, at: string) =>
			JSON.stringify(new Date(Date.parse(at) + delta).toISOString().replace('.000Z', 'Z'))
		);
	return Buffer.from(moved, 'utf8');
}

const servers: Partial<Record<App, http.Server>> = {};
const base: Partial<Record<App, string>> = {};
let seen: { app: App; method: string; path: string; key: string | undefined }[] = [];

test.beforeAll(async () => {
	for (const app of ['radarr', 'lidarr'] as App[]) {
		const bodies = fixtures(app);
		const server = http.createServer((req, res) => {
			const url = new URL(req.url ?? '/', 'http://localhost');
			const key = req.headers['x-api-key'] as string | undefined;
			seen.push({ app, method: req.method ?? '', path: url.pathname, key });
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
			res.end(
				url.pathname.endsWith('/calendar') ? shift(body, url.searchParams.get('start')) : body
			);
		});
		await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
		servers[app] = server;
		base[app] = `http://127.0.0.1:${(server.address() as AddressInfo).port}/${app}`;
	}
});

test.afterAll(async () => {
	for (const server of Object.values(servers)) {
		await new Promise<void>((resolve) => server.close(() => resolve()));
	}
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
		expect(r.path.startsWith(`/${r.app}/api/${api[r.app]}/`)).toBe(true);
	}
}

test('a Radarr connection and a calendar card for digital releases', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Radarr server' });
	await expect(form).toContainText('In Radarr: Settings → General → Security → API Key');
	await form.getByLabel('Name', { exact: true }).fill('Movies');
	await form.getByLabel('Server address').fill(`${base.radarr}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Radarr server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
	await expect(kinds.getByRole('button', { name: 'Radarr: queue' })).toBeVisible();
	await expect(kinds.getByRole('button', { name: 'Radarr: health' })).toBeVisible();
	await expect(kinds.getByRole('button', { name: 'Lidarr: calendar' })).toBeVisible();
	await kinds.getByRole('button', { name: 'Radarr: calendar' }).click();
	const card = page.getByRole('dialog', { name: 'New card: Radarr: calendar' });
	await expect(card.getByLabel('Radarr server')).toHaveValue(/.+/);
	await expect(card.getByLabel('Days ahead')).toHaveValue('7');
	// The select sits in its label, so its name also holds the chosen option.
	const release = card.getByRole('combobox', { name: 'Release' });
	await expect(release).toHaveValue('any');
	await expect(release.locator('option')).toHaveText([
		'',
		'Any release',
		'In cinemas',
		'Digital release',
		'Physical release'
	]);
	await release.selectOption({ label: 'Digital release' });
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	expect(JSON.parse(text)).toMatchObject({ connections: [{ integration: 'radarr' }] });

	const calendar = page.locator('[data-view="list"]');
	await expect(calendar.getByRole('heading')).toHaveText('Radarr: calendar');
	// Digital releases only: Paper Harbor is only in cinemas this week.
	const movies = calendar.getByRole('listitem');
	await expect(movies).toHaveCount(3);
	await expect(movies.nth(0)).toContainText('Lantern Bay (2026)');
	await expect(movies.nth(1)).toContainText('The Last Orchard (2025)');
	await expect(movies.nth(2)).toContainText('Quiet Signal');
	await expect(calendar.getByRole('link', { name: 'Lantern Bay (2026)' })).toHaveAttribute(
		'href',
		`${base.radarr}/movie/915001`
	);
	// A slug that is not one gives no link.
	await expect(calendar.getByRole('link', { name: 'Quiet Signal' })).toHaveCount(0);
	await expect(calendar.locator('time')).toHaveCount(3);

	expectOnlyKeyedGets();
	expect(seen.map((r) => r.path)).toContain('/radarr/api/v3/system/status');
});

const connections = () => [
	{ id: 'cMovies', integration: 'radarr', name: 'Movies', options: { url: base.radarr } },
	{ id: 'cMusic', integration: 'lidarr', name: 'Music', options: { url: base.lidarr } }
];

async function seedCards(request: Parameters<typeof seed>[0], types: string[]) {
	const cards = types.map((type, i) => ({
		id: `c${i}`,
		type,
		w: 2,
		h: 3,
		options: { connection: type.startsWith('radarr') ? 'cMovies' : 'cMusic' }
	}));
	await seed(request, board(cards, connections()));
	for (const id of ['cMovies', 'cMusic']) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value: KEY } });
		expect(put.ok()).toBe(true);
	}
}

test('Radarr and Lidarr queues', async ({ page, request }) => {
	await seedCards(request, ['radarr.queue', 'lidarr.queue']);
	await page.goto('/');
	const views = page.locator('[data-view="progress"]');
	await expect(views).toHaveCount(2);

	const movies = views.nth(0);
	await expect(movies.getByRole('heading')).toHaveText('Radarr: queue');
	await expect(movies.getByRole('listitem')).toHaveCount(5);
	await expect(movies.getByRole('link', { name: 'Lantern Bay (2026)' })).toHaveAttribute(
		'href',
		`${base.radarr}/movie/915001`
	);
	await expect(movies).toContainText('Bluray-1080p');
	await expect(
		movies.getByRole('progressbar', { name: 'Progress of Lantern Bay (2026)' })
	).toHaveAttribute('value', '75');
	await expect(movies).toContainText('Unknown.Movie.2024.1080p.WEB');
	await expect(movies.getByRole('link', { name: 'Quiet Signal (2024)' })).toHaveCount(0);
	await expect(movies.getByRole('img', { name: 'Warning' })).toHaveCount(1);
	await expect(movies.getByRole('img', { name: 'Error' })).toHaveCount(1);

	const music = views.nth(1);
	await expect(music.getByRole('heading')).toHaveText('Lidarr: queue');
	await expect(music.getByRole('listitem')).toHaveCount(5);
	await expect(music.getByRole('link', { name: 'Harbor Songs' })).toHaveAttribute(
		'href',
		`${base.lidarr}/artist/${LANTERNS}`
	);
	await expect(music).toContainText('Copper Choir');
	// importFailed and downloadFailed are errors; a bad artist id gives no link.
	await expect(music.getByRole('img', { name: 'Error' })).toHaveCount(2);
	await expect(music.getByRole('link', { name: 'Harvest' })).toHaveCount(0);

	expectOnlyKeyedGets();
});

test('Lidarr calendar and both health cards', async ({ page, request }) => {
	await seedCards(request, ['lidarr.calendar', 'radarr.health', 'lidarr.health']);
	await page.goto('/');
	const views = page.locator('[data-view="list"]');
	await expect(views).toHaveCount(3);

	const calendar = views.nth(0);
	await expect(calendar.getByRole('heading')).toHaveText('Lidarr: calendar');
	const albums = calendar.getByRole('listitem');
	// Sorted by release date; albums with no date or no title are left out.
	await expect(albums).toHaveCount(3);
	await expect(albums.nth(0)).toContainText('Low Tide Live');
	await expect(albums.nth(0)).toContainText('Copper Choir');
	await expect(albums.nth(1)).toContainText('Harbor Songs II');
	await expect(albums.nth(2)).toContainText('Untitled Sessions');
	await expect(calendar.getByRole('link', { name: 'Harbor Songs II' })).toHaveAttribute(
		'href',
		`${base.lidarr}/artist/${LANTERNS}`
	);
	await expect(calendar.getByRole('link', { name: 'Low Tide Live' })).toHaveCount(0);

	for (const [i, app] of [
		[1, 'Radarr'],
		[2, 'Lidarr']
	] as const) {
		const health = views.nth(i);
		await expect(health.getByRole('heading')).toHaveText(`${app}: health`);
		const checks = health.getByRole('listitem');
		await expect(checks).toHaveCount(3);
		await expect(checks.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
		await expect(checks.nth(1).getByRole('img', { name: 'Notice' })).toBeVisible();
		await expect(checks.nth(2).getByRole('img', { name: 'Error' })).toBeVisible();
		await expect(checks.nth(0).getByRole('link')).toHaveAttribute(
			'href',
			`https://wiki.servarr.com/${app.toLowerCase()}/system#indexers-are-unavailable-due-to-failures`
		);
		await expect(health).not.toContainText('Download clients are fine');
	}

	expectOnlyKeyedGets();
	expect(seen.some((r) => r.app === 'lidarr' && r.path === '/lidarr/api/v1/calendar')).toBe(true);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('card names follow the language', async ({ page, request }) => {
		await seedCards(request, ['radarr.calendar', 'lidarr.queue']);
		await page.goto('/');
		const calendar = page.locator('[data-view="list"]');
		await expect(calendar.getByRole('heading')).toHaveText('Radarr: calendario');
		// Any release by default: four movies, each once.
		await expect(calendar.getByRole('listitem')).toHaveCount(4);
		await expect(calendar.getByRole('listitem').nth(0)).toContainText('Paper Harbor (2026)');
		const queue = page.locator('[data-view="progress"]');
		await expect(queue.getByRole('heading')).toHaveText('Lidarr: cola');
		await expect(queue.getByRole('img', { name: 'En pausa' })).toHaveCount(1);
	});
});
