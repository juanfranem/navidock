import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Upcoming card (M12c, ADR 0060) against the real server: the Sonarr,
// Radarr and Lidarr APIs are served by three local servers this file starts,
// never the network. Each answers only GET requests that carry its own key.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

type App = 'sonarr' | 'radarr' | 'lidarr';
const APPS: App[] = ['sonarr', 'radarr', 'lidarr'];
const api: Record<App, string> = { sonarr: 'v3', radarr: 'v3', lidarr: 'v1' };
const KEY: Record<App, string> = {
	sonarr: '9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b',
	radarr: '7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d',
	lidarr: '5c4d3e2f1a0b9c8d7e6f5a4b3c2d1e0f'
};
const CONN: Record<App, string> = { sonarr: 'cShows', radarr: 'cMovies', lidarr: 'cMusic' };
const NAME: Record<App, string> = { sonarr: 'Shows', radarr: 'Movies', lidarr: 'Music' };
// The fixtures' "now": calendar dates are shifted by (start − ANCHOR) so the
// window the server asks for always holds them, whatever today is.
const ANCHOR = Date.parse('2026-12-08T10:30:00Z');

/** Moves every full timestamp of a fixture, fractions of a second included. */
function shift(body: Buffer, start: string | null): Buffer {
	const delta = start ? Date.parse(start) - ANCHOR : 0;
	const moved = body
		.toString('utf8')
		.replace(/"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)"/g, (_, at: string) =>
			JSON.stringify(new Date(Date.parse(at) + delta).toISOString().replace('.000Z', 'Z'))
		);
	return Buffer.from(moved, 'utf8');
}

const servers: Partial<Record<App, http.Server>> = {};
const base: Partial<Record<App, string>> = {};
let seen: { app: App; method: string; path: string; key: string | undefined }[] = [];
/** What each fake answers to an authorised calendar request: 200, or an error status. */
const status: Record<App, number> = { sonarr: 200, radarr: 200, lidarr: 200 };

test.beforeAll(async () => {
	for (const app of APPS) {
		const calendar = readFileSync(
			path.join(import.meta.dirname, `../../internal/integration/${app}/testdata/calendar.json`)
		);
		const server = http.createServer((req, res) => {
			const url = new URL(req.url ?? '/', 'http://localhost');
			const key = req.headers['x-api-key'] as string | undefined;
			seen.push({ app, method: req.method ?? '', path: url.pathname, key });
			if (key !== KEY[app]) {
				res.writeHead(401).end();
				return;
			}
			if (req.method !== 'GET' || url.pathname !== `/${app}/api/${api[app]}/calendar`) {
				res.writeHead(404).end();
				return;
			}
			if (status[app] !== 200) {
				res.writeHead(status[app]).end();
				return;
			}
			res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
			res.end(shift(calendar, url.searchParams.get('start')));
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

const connections = () =>
	APPS.map((app) => ({
		id: CONN[app],
		integration: app,
		name: NAME[app],
		options: { url: base[app] }
	}));

function board(cards: unknown[] = []) {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		connections: connections(),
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

const upcoming = (extra: Record<string, unknown> = {}, options: Record<string, unknown> = {}) => ({
	id: 'cUp',
	type: 'arr.upcoming',
	w: 2,
	h: 4,
	options: { sonarr: CONN.sonarr, radarr: CONN.radarr, lidarr: CONN.lidarr, limit: 12, ...options },
	...extra
});

async function saveKeys(request: Parameters<typeof seed>[0]) {
	for (const app of APPS) {
		const put = await request.put(`/api/connections/${CONN[app]}/secret`, {
			data: { value: KEY[app] }
		});
		expect(put.ok()).toBe(true);
	}
}

test.beforeEach(async ({ request }) => {
	seen = [];
	status.sonarr = status.radarr = status.lidarr = 200;
	await seed(request, board());
	await saveKeys(request);
});

/** Every request each fake saw was a GET on its own API root with its own key. */
function expectOnlyOwnKeys(apps: App[] = APPS) {
	for (const app of apps) expect(seen.some((r) => r.app === app)).toBe(true);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', key: KEY[r.app] });
		expect(r.path).toBe(`/${r.app}/api/${api[r.app]}/calendar`);
	}
}

test('an Upcoming card added through the form shows the three calendars together', async ({
	page,
	request
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await page.getByRole('button', { name: '+ Add card' }).click();
	const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
	await kinds.getByRole('button', { name: 'Upcoming (Sonarr, Radarr, Lidarr)' }).click();
	const form = page.getByRole('dialog', { name: 'New card: Upcoming (Sonarr, Radarr, Lidarr)' });
	// A select sits in its label, so its name also holds its options.
	const server = (app: App) =>
		form.getByRole('combobox', { name: new RegExp(`^${app} server`, 'i') });

	// Optional fields: "Not used" first, never chosen for the user, even with
	// exactly one connection of that app.
	for (const app of APPS) {
		const field = server(app);
		await expect(field).toHaveValue('');
		await expect(field.locator('option')).toHaveText(['Not used', NAME[app]]);
	}
	// At least one app is needed.
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toBeVisible();
	await expect(form.locator('.error')).toHaveText(['required', 'required', 'required']);

	await server('sonarr').selectOption({ label: 'Shows' });
	await expect(form.locator('.error')).toHaveCount(0);
	await server('radarr').selectOption({ label: 'Movies' });
	await server('lidarr').selectOption({ label: 'Music' });
	await expect(form.getByLabel('Days ahead')).toHaveValue('7');
	await form.getByLabel('Items shown').fill('12');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// What was stored: the three connection ids, no key.
	const text = await (await request.get('/api/config')).text();
	for (const app of APPS) expect(text).not.toContain(KEY[app]);
	const stored = JSON.parse(text) as { boards: { sections: { cards: unknown[] }[] }[] };
	expect(stored.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'arr.upcoming',
		options: { sonarr: 'cShows', radarr: 'cMovies', lidarr: 'cMusic', limit: 12 }
	});

	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('heading')).toHaveText('Upcoming (Sonarr, Radarr, Lidarr)');
	const rows = list.getByRole('listitem');
	await expect(rows).toHaveCount(11);
	// Soonest first (ties by title), each row naming its app.
	const expected = [
		['Low Tide Live', 'Lidarr · Copper Choir'],
		['Paper Harbor (2026)', 'Radarr'],
		['Harbor Lights', 'Sonarr · S02E06 · Low Tide'],
		['Lantern Bay (2026)', 'Radarr'],
		['Paper Planets', 'Sonarr · S03E04 · Orbit'],
		['Harbor Songs II', 'Lidarr · The Lanterns'],
		['The Last Orchard (2025)', 'Radarr'],
		['Behind the Waves', 'Sonarr · S00E03'],
		['Untitled Sessions', 'Lidarr'],
		['Glass Orchard', 'Sonarr · S01E01 · Seedlings'],
		['Quiet Signal', 'Radarr']
	];
	for (const [i, [title, source]] of expected.entries()) {
		await expect(rows.nth(i)).toContainText(title);
		await expect(rows.nth(i)).toContainText(source);
	}
	await expect(list.getByRole('link', { name: 'Harbor Lights' })).toHaveAttribute(
		'href',
		`${base.sonarr}/series/harbor-lights`
	);
	await expect(list.getByRole('link', { name: 'Lantern Bay (2026)' })).toHaveAttribute(
		'href',
		`${base.radarr}/movie/915001`
	);
	await expect(list.getByRole('link', { name: 'Harbor Songs II' })).toHaveAttribute(
		'href',
		`${base.lidarr}/artist/0f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0`
	);
	await expect(list.locator('time')).toHaveCount(11);

	expectOnlyOwnKeys();
});

test('the stat variant shows how many were found', async ({ page, request }) => {
	await seed(request, board([upcoming({ w: 1, h: 1, variant: 'stat' }, { limit: 3 })]));
	await page.goto('/');
	// Eleven in the window, three shown on the list: the stat counts before the cut.
	await expect(page.locator('.stat .value')).toHaveText('11');
	expectOnlyOwnKeys();
});

test('one app down: the others stay, with one warning row for it', async ({ page, request }) => {
	await seed(request, board([upcoming()]));
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('listitem')).toHaveCount(11);
	await expect(list).not.toContainText('did not answer');

	// Radarr starts answering 500; saving a key again makes the card fetch again.
	status.radarr = 500;
	const put = await request.put(`/api/connections/${CONN.radarr}/secret`, {
		data: { value: KEY.radarr }
	});
	expect(put.ok()).toBe(true);
	await page.reload();
	const rows = page.locator('[data-view="list"]').getByRole('listitem');
	// Sonarr 4 + Lidarr 3 + the warning row for Radarr.
	await expect(rows).toHaveCount(8);
	await expect(rows.nth(0)).toContainText('Radarr did not answer');
	await expect(rows.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(rows.filter({ hasText: 'Harbor Lights' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'Harbor Songs II' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'Lantern Bay' })).toHaveCount(0);

	// A wrong key is told apart from a server that is down.
	status.radarr = 200;
	const wrong = await request.put(`/api/connections/${CONN.radarr}/secret`, {
		data: { value: 'not-the-radarr-key-00000000' }
	});
	expect(wrong.ok()).toBe(true);
	await page.reload();
	await expect(rows.nth(0)).toContainText('Radarr: check the API key');
	await expect(rows).toHaveCount(8);

	// Every request still carried only its own server's key, or the wrong one
	// to Radarr alone: never a key to another app.
	for (const r of seen) {
		expect(r.method).toBe('GET');
		if (r.app !== 'radarr') expect(r.key).toBe(KEY[r.app]);
		else expect([KEY.radarr, 'not-the-radarr-key-00000000']).toContain(r.key);
	}
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its warning follow the language', async ({ page, request }) => {
		status.lidarr = 500;
		await seed(request, board([upcoming()]));
		await page.goto('/');
		const list = page.locator('[data-view="list"]');
		await expect(list.getByRole('heading')).toHaveText(
			'Próximos estrenos (Sonarr, Radarr, Lidarr)'
		);
		await expect(list.getByRole('listitem').nth(0)).toContainText('Lidarr no responde');
		await expect(list).toContainText('Sonarr · S02E06 · Low Tide');
	});
});
