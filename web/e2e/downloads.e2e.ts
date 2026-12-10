import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The merged Downloads card (M18a, ADR 0071) against local fake qBittorrent,
// Transmission and SABnzbd servers, never the network. The fixtures are the
// ones of the single-client e2e files and of the Go tests.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const QB_USER = 'admin';
const QB_PASSWORD = 'correct-horse-battery';
const TR_USER = 'ana';
const TR_PASSWORD = 'tr-correct-horse-battery';
const API_KEY = '0123456789abcdef0123456789abcdef';
const SID = 'e2e-session-value-0123456789';
const TOKEN = 'e2e-session-id-0123456789';
const BASIC = 'Basic ' + Buffer.from(`${TR_USER}:${TR_PASSWORD}`).toString('base64');
const dir = path.join(import.meta.dirname, '../../internal/integration');
const qbBodies: Record<string, Buffer> = {
	'/api/v2/torrents/info': readFileSync(path.join(dir, 'qbittorrent/testdata/torrents-info.json')),
	'/api/v2/transfer/info': readFileSync(path.join(dir, 'qbittorrent/testdata/transfer-info.json')),
	'/api/v2/app/version': Buffer.from('v5.0.2')
};
const torrents = readFileSync(path.join(dir, 'transmission/testdata/torrent-get.json'));
const session = readFileSync(path.join(dir, 'transmission/testdata/session-get.json'));
const queue = readFileSync(path.join(dir, 'sabnzbd/testdata/queue.json'));

let qb: http.Server;
let tr: http.Server;
let sab: http.Server;
const base = { qb: '', tr: '', sab: '' };
let cookieName = '';
let sabStatus = 200;
const seenKeys: (string | null)[] = [];

test.beforeAll(async () => {
	qb = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (url.pathname === '/api/v2/auth/login') {
			let data = '';
			req.on('data', (c) => (data += c));
			req.on('end', () => {
				const form = new URLSearchParams(data);
				if (form.get('username') !== QB_USER || form.get('password') !== QB_PASSWORD) {
					res.writeHead(200).end('Fails.');
					return;
				}
				res.writeHead(200, { 'Set-Cookie': `${cookieName}=${SID}; HttpOnly; path=/` });
				res.end('Ok.');
			});
			return;
		}
		const body = qbBodies[url.pathname];
		if (req.headers.cookie !== `${cookieName}=${SID}`) {
			res.writeHead(403).end('Forbidden');
		} else if (!body) {
			res.writeHead(404).end();
		} else {
			res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
			res.end(body);
		}
	});
	tr = http.createServer((req, res) => {
		let data = '';
		req.on('data', (c) => (data += c));
		req.on('end', () => {
			let method = '';
			try {
				method = (JSON.parse(data) as { method: string }).method;
			} catch {
				// not JSON
			}
			if (req.headers.authorization !== BASIC) {
				res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="Transmission"' }).end();
			} else if (req.headers['x-transmission-session-id'] !== TOKEN) {
				res.writeHead(409, { 'X-Transmission-Session-Id': TOKEN }).end('409: Conflict');
			} else if (method === 'torrent-get' || method === 'session-get') {
				res.writeHead(200, { 'Content-Type': 'application/json' });
				res.end(method === 'torrent-get' ? torrents : session);
			} else {
				res.writeHead(405).end();
			}
		});
	});
	sab = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seenKeys.push(url.searchParams.get('apikey'));
		if (sabStatus !== 200) {
			res.writeHead(sabStatus).end('boom');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		if (url.pathname !== '/api' || url.searchParams.get('apikey') !== API_KEY) {
			res.end('{"status": false, "error": "API Key Incorrect"}');
			return;
		}
		res.end(queue);
	});
	for (const s of [qb, tr, sab])
		await new Promise<void>((resolve) => s.listen(0, '127.0.0.1', resolve));
	const port = (s: http.Server) => (s.address() as AddressInfo).port;
	base.qb = `http://127.0.0.1:${port(qb)}`;
	base.tr = `http://127.0.0.1:${port(tr)}`;
	base.sab = `http://127.0.0.1:${port(sab)}`;
	cookieName = `QBT_SID_${port(qb)}`;
});

test.afterAll(async () => {
	for (const s of [qb, tr, sab]) await new Promise<void>((resolve) => s.close(() => resolve()));
});

const connections = () => [
	{
		id: 'cQb',
		integration: 'qbittorrent',
		name: 'Torrents',
		options: { url: base.qb, username: QB_USER }
	},
	{
		id: 'cTr',
		integration: 'transmission',
		name: 'Seedbox',
		options: { url: base.tr, username: TR_USER }
	},
	{ id: 'cSab', integration: 'sabnzbd', name: 'Usenet', options: { url: base.sab } }
];

function board(cards: unknown[] = []) {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		connections: connections(),
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sDl', title: 'Downloads', span: 3, cards }]
			}
		]
	});
}

async function saveSecret(request: Parameters<typeof seed>[0], id: string, value: string) {
	const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
	expect(put.ok()).toBe(true);
}

test.beforeEach(async ({ request }) => {
	sabStatus = 200;
	seenKeys.length = 0;
	await seed(request, board());
	await saveSecret(request, 'cQb', QB_PASSWORD);
	await saveSecret(request, 'cTr', TR_PASSWORD);
	await saveSecret(request, 'cSab', API_KEY);
});

test('a Downloads card added through the form shows the three clients together', async ({
	page,
	request
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)' })
		.click();
	const form = page.getByRole('dialog', {
		name: 'New card: Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)'
	});
	// At least one client is needed.
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form.locator('.error')).toHaveText([
		'required',
		'required',
		'required',
		'required',
		'required'
	]);
	const server = (name: RegExp) => form.getByRole('combobox', { name });
	await server(/^qbittorrent/i).selectOption({ label: 'Torrents' });
	await server(/^transmission/i).selectOption({ label: 'Seedbox' });
	await server(/^sabnzbd/i).selectOption({ label: 'Usenet' });
	await form.getByLabel('Items shown').fill('50');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// What was stored: the three connection ids, no secret.
	const text = await (await request.get('/api/config')).text();
	for (const secret of [QB_PASSWORD, TR_PASSWORD, API_KEY]) expect(text).not.toContain(secret);
	const stored = JSON.parse(text) as { boards: { sections: { cards: unknown[] }[] }[] };
	expect(stored.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'downloads.queue',
		options: { qbittorrent: 'cQb', transmission: 'cTr', sabnzbd: 'cSab', limit: 50 }
	});

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText(/Downloads/);
	const rows = view.getByRole('listitem');
	await expect(rows.filter({ hasText: 'qBittorrent' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'Transmission' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'SABnzbd' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(0);
});

test('the stat variant shows the summed speeds', async ({ page, request }) => {
	await seed(
		request,
		board([
			{
				id: 'cDl',
				type: 'downloads.queue',
				w: 1,
				h: 1,
				variant: 'stat',
				options: { qbittorrent: 'cQb', transmission: 'cTr', sabnzbd: 'cSab' }
			}
		])
	);
	await page.goto('/');
	// The three clients' download speeds add up; so do their uploads.
	await expect(page.locator('.stat .value')).toHaveText('15.2');
	await expect(page.locator('.stat .unit')).toHaveText('MiB/s');
	await expect(page.locator('.stat')).toContainText('↑ 7.5 KiB/s');
});

test('SABnzbd down: the torrents stay, with one warning row for it', async ({ page, request }) => {
	await seed(
		request,
		board([
			{
				id: 'cDl',
				type: 'downloads.queue',
				w: 2,
				h: 4,
				options: { qbittorrent: 'cQb', transmission: 'cTr', sabnzbd: 'cSab', limit: 50 }
			}
		])
	);
	await page.goto('/');
	const rows = page.locator('[data-view="progress"]').getByRole('listitem');
	await expect(rows.filter({ hasText: 'SABnzbd' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(0);

	// SABnzbd starts answering 500; saving the key again makes the card fetch again.
	sabStatus = 500;
	await saveSecret(request, 'cSab', API_KEY);
	await page.reload();
	await expect(rows.nth(0)).toContainText('SABnzbd did not answer');
	await expect(rows.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'qBittorrent' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'Transmission' }).first()).toBeVisible();
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its warning row speak Spanish', async ({ page, request }) => {
		await seed(
			request,
			board([
				{
					id: 'cDl',
					type: 'downloads.queue',
					w: 2,
					h: 4,
					options: { qbittorrent: 'cQb', sabnzbd: 'cSab', limit: 50 }
				}
			])
		);
		sabStatus = 500;
		await saveSecret(request, 'cSab', API_KEY);
		await page.goto('/');
		const view = page.locator('[data-view="progress"]');
		await expect(view.getByRole('heading')).toHaveText(
			'Descargas (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)'
		);
		await expect(view.getByRole('listitem').nth(0)).toContainText('SABnzbd no responde');
	});
});
