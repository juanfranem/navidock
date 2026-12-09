import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The merged Now playing card (M18d) against local fake Jellyfin, Plex and Emby
// servers, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const JF_KEY = 'jf-e2e-key-0123456789abcdef';
const PLEX_TOKEN = 'plex-e2e-token-ABCDEF';
const EMBY_KEY = 'emby-e2e-key-fedcba9876543210';
const fixture = (name: string, file: string) =>
	readFileSync(
		path.join(import.meta.dirname, `../../internal/integration/${name}/testdata/${file}`)
	);
const jfSessions = fixture('jellyfin', 'sessions.json');
const plexSessions = fixture('plex', 'sessions.json');
const embySessions = fixture('emby', 'sessions.json');

let servers: http.Server[] = [];
const base = { jf: '', plex: '', emby: '' };
let plexStatus = 200;

function serve(handler: http.RequestListener): http.Server {
	const s = http.createServer(handler);
	servers.push(s);
	return s;
}

function json(body: Buffer) {
	return (res: http.ServerResponse) => {
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	};
}

test.beforeAll(async () => {
	const jf = serve((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (req.headers.authorization !== `MediaBrowser Token="${JF_KEY}"`) {
			res.writeHead(401).end();
		} else if (url.pathname !== '/Sessions') {
			res.writeHead(404).end();
		} else {
			json(jfSessions)(res);
		}
	});
	const plex = serve((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (req.headers['x-plex-token'] !== PLEX_TOKEN) {
			res.writeHead(401).end();
		} else if (plexStatus !== 200) {
			res.writeHead(plexStatus).end('boom');
		} else if (url.pathname !== '/status/sessions') {
			res.writeHead(404).end();
		} else {
			json(plexSessions)(res);
		}
	});
	const emby = serve((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (req.headers['x-emby-token'] !== EMBY_KEY) {
			res.writeHead(401).end();
		} else if (url.pathname !== '/emby/Sessions') {
			res.writeHead(404).end();
		} else {
			json(embySessions)(res);
		}
	});
	for (const s of servers) await new Promise<void>((r) => s.listen(0, '127.0.0.1', r));
	const origin = (s: http.Server) => `http://127.0.0.1:${(s.address() as AddressInfo).port}`;
	base.jf = origin(jf);
	base.plex = origin(plex);
	base.emby = origin(emby);
});

test.afterAll(async () => {
	for (const s of servers) await new Promise<void>((r) => s.close(() => r()));
	servers = [];
});

const card = {
	id: 'cNp',
	type: 'nowplaying.sessions',
	w: 2,
	h: 4,
	options: { jellyfin: 'cJf', plex: 'cPlex', emby: 'cEmby', limit: 20 }
};

function board() {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		connections: [
			{ id: 'cJf', integration: 'jellyfin', name: 'Den Jellyfin', options: { url: base.jf } },
			{ id: 'cPlex', integration: 'plex', name: 'Attic Plex', options: { url: base.plex } },
			{ id: 'cEmby', integration: 'emby', name: 'Garage Emby', options: { url: base.emby } }
		],
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sNp', title: 'Media', span: 3, cards: [card] }]
			}
		]
	});
}

async function saveSecrets(request: Parameters<typeof seed>[0]) {
	const secrets: [string, string][] = [
		['cJf', JF_KEY],
		['cPlex', PLEX_TOKEN],
		['cEmby', EMBY_KEY]
	];
	for (const [id, value] of secrets) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
		expect(put.ok()).toBe(true);
	}
}

test.beforeEach(async ({ request }) => {
	plexStatus = 200;
	await seed(request, board());
	await saveSecrets(request);
});

test('the Now playing card lists the streams of the three servers, each naming its server', async ({
	page
}) => {
	await page.goto('/');
	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText(/Now playing/);
	const rows = view.getByRole('listitem');
	await expect(rows.filter({ hasText: 'Slow Harbor' })).toContainText('Garage Emby');
	await expect(rows.filter({ hasText: 'Harbor News 24' })).toContainText('Den Jellyfin');
	await expect(rows.filter({ hasText: 'Attic Plex' }).first()).toBeVisible();
	await expect(rows).toHaveCount(10);
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(0);
	// Users and devices stay out unless the card asks for them.
	await expect(view).not.toContainText('alice');
});

test('Plex down: the other rows stay, with one warning row', async ({ page, request }) => {
	plexStatus = 500;
	// Saving the token again makes the card fetch again.
	await saveSecrets(request);
	await page.goto('/');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows.nth(0)).toContainText('Plex did not answer');
	await expect(rows.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'Slow Harbor' })).toBeVisible();
	await expect(rows.filter({ hasText: 'Harbor News 24' })).toBeVisible();
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its warning row speak Spanish', async ({ page, request }) => {
		plexStatus = 500;
		await saveSecrets(request);
		await page.goto('/');
		const view = page.locator('[data-view="progress"]');
		await expect(view.getByRole('heading')).toHaveText(
			'Reproduciendo ahora (Jellyfin, Plex, Emby)'
		);
		await expect(view.getByRole('listitem').nth(0)).toContainText('Plex no responde');
	});
});
