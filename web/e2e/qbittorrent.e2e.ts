import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in qBittorrent integration against the real server (M14a1): the
// Web UI API is a local server this file starts, never the network. It signs
// in with a form and a cookie, like qBittorrent, and answers 403 without one.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER_NAME = 'admin';
const PASSWORD = 'correct-horse-battery';
const SID = 'e2e-session-value-0123456789';
const testdata = path.join(import.meta.dirname, '../../internal/integration/qbittorrent/testdata');
const bodies: Record<string, Buffer> = {
	'/api/v2/torrents/info': readFileSync(path.join(testdata, 'torrents-info.json')),
	'/api/v2/transfer/info': readFileSync(path.join(testdata, 'transfer-info.json')),
	'/api/v2/app/version': Buffer.from('v5.0.2')
};

let qbt: http.Server;
let base: string;
let cookieName: string;
let logins = 0;
let seen: { method: string; path: string; cookie: string | undefined }[] = [];

test.beforeAll(async () => {
	qbt = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (url.pathname === '/api/v2/auth/login') {
			let data = '';
			req.on('data', (c) => (data += c));
			req.on('end', () => {
				logins++;
				const form = new URLSearchParams(data);
				if (
					req.method !== 'POST' ||
					form.get('username') !== USER_NAME ||
					form.get('password') !== PASSWORD
				) {
					res.writeHead(200).end('Fails.');
					return;
				}
				res.writeHead(200, { 'Set-Cookie': `${cookieName}=${SID}; HttpOnly; path=/` });
				res.end('Ok.');
			});
			return;
		}
		seen.push({ method: req.method ?? '', path: url.pathname, cookie: req.headers.cookie });
		const body = bodies[url.pathname];
		if (req.headers.cookie !== `${cookieName}=${SID}`) {
			res.writeHead(403).end('Forbidden');
			return;
		}
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => qbt.listen(0, '127.0.0.1', resolve));
	const port = (qbt.address() as AddressInfo).port;
	base = `http://127.0.0.1:${port}`;
	cookieName = `QBT_SID_${port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => qbt.close(() => resolve()));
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
				sections: [{ id: 'sDl', title: 'Downloads', span: 3, cards }]
			}
		]
	});
}

test.beforeEach(async ({ request }) => {
	seen = [];
	logins = 0;
	await seed(request, board());
});

const connection = () => [
	{
		id: 'cQbt',
		integration: 'qbittorrent',
		name: 'Torrents',
		options: { url: base, username: USER_NAME }
	}
];

async function seedCard(request: Parameters<typeof seed>[0], w = 2, extra = {}) {
	await seed(
		request,
		board(
			[
				{
					id: 'tq',
					type: 'qbittorrent.torrents',
					w,
					h: 3,
					options: { connection: 'cQbt', ...extra }
				}
			],
			connection()
		)
	);
	const put = await request.put('/api/connections/cQbt/secret', { data: { value: PASSWORD } });
	expect(put.ok()).toBe(true);
}

test('a qBittorrent connection and a torrents card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'qBittorrent server' });
	await expect(form).toContainText('NaviDock signs in with it and only reads');
	await form.getByLabel('Name', { exact: true }).fill('Torrents');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('User name').fill(USER_NAME);
	await form.getByLabel('Password').fill(PASSWORD);
	// Over plain http the password goes unencrypted: the form says so.
	await expect(form).toContainText('The password will be sent unencrypted');
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	const loginsAfterTest = logins;
	expect(loginsAfterTest).toBe(1);
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('qBittorrent server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
	await kinds.getByRole('button', { name: 'qBittorrent: torrents' }).click();
	const card = page.getByRole('dialog', { name: 'New card: qBittorrent: torrents' });
	await expect(card.getByLabel('qBittorrent server')).toHaveValue(/.+/);
	await expect(card.getByLabel('Items shown')).toHaveValue('10');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The password is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({
		connections: [{ integration: 'qbittorrent' }]
	});

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('qBittorrent: torrents');
	await expect(view.getByRole('listitem')).toHaveCount(8);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of ubuntu-24.04-desktop-amd64.iso' })
	).toHaveAttribute('value', '42');
	await expect(view.getByRole('img', { name: 'In progress' })).toHaveCount(2);
	await expect(view.getByRole('img', { name: 'Paused' })).toHaveCount(2);
	await expect(view.getByRole('img', { name: 'Queued' })).toHaveCount(2);
	await expect(view.getByRole('img', { name: 'Error' })).toHaveCount(1);
	await expect(view).toContainText('5.0 MiB/s');
	// The finished torrent is not listed under "unfinished downloads".
	await expect(view).not.toContainText('archlinux-2024.iso');

	// The card's fetch signed in once, and every request carried the cookie.
	expect(logins - loginsAfterTest).toBe(1);
	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', cookie: `${cookieName}=${SID}` });
	}
});

test('a wrong password shows the refusal and is not retried at once', async ({ page, request }) => {
	await seedCard(request);
	await request.put('/api/connections/cQbt/secret', { data: { value: 'not-the-password' } });
	await page.goto('/');
	const view = page.locator('[data-view="progress"]');
	await expect(view).toContainText('The service refused the credentials');
	await page.reload();
	await expect(view).toContainText('The service refused the credentials');
	expect(logins).toBe(1);
	expect(seen).toEqual([]);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('card name, states and speed follow the language', async ({ page, request }) => {
		await seedCard(request);
		await page.goto('/');
		const view = page.locator('[data-view="progress"]');
		await expect(view.getByRole('heading')).toHaveText('qBittorrent: torrents');
		await expect(view.getByRole('img', { name: 'En pausa' })).toHaveCount(2);
		await expect(view.getByRole('img', { name: 'En cola' })).toHaveCount(2);
		await expect(view.getByRole('img', { name: 'En curso' })).toHaveCount(2);
		expect(logins).toBe(1);
	});
});

test.describe('with login on', () => {
	const ADMIN = 'admin';
	const ADMIN_PASSWORD = 'password1';

	test.afterEach(async ({ page }) => {
		const body = { enabled: false, guestView: false };
		let res = await page.request.put('/api/auth/settings', { data: body });
		if (res.status() === 401) {
			await page.request.post('/api/auth/login', {
				data: { username: ADMIN, password: ADMIN_PASSWORD }
			});
			res = await page.request.put('/api/auth/settings', { data: body });
		}
		expect(res.ok()).toBe(true);
	});

	test('guests see no torrents and the server sees no request', async ({ page, request }) => {
		await seedCard(request);
		const on = await page.request.put('/api/auth/settings', {
			data: { enabled: true, guestView: true, admin: { username: ADMIN, password: ADMIN_PASSWORD } }
		});
		expect(on.ok()).toBe(true);
		await page.goto('/');
		await expect(page.locator('[data-view="progress"]').getByRole('listitem')).toHaveCount(8);

		// A card nobody loaded yet, so a guest's request would have to fetch it.
		const current = await page.request.get('/api/config');
		const doc = JSON.parse(await current.text()) as {
			boards: { sections: { cards: { options: Record<string, unknown> }[] }[] }[];
		};
		doc.boards[0].sections[0].cards[0].options.limit = 7;
		const saved = await page.request.put('/api/config', {
			data: doc,
			headers: { 'If-Match': current.headers()['etag'] }
		});
		expect(saved.ok()).toBe(true);

		await page.context().clearCookies();
		seen = [];
		logins = 0;
		await page.reload();
		await expect(page.locator('[data-view="progress"]')).toContainText('Sign in to see this card');
		await expect(page.getByText('ubuntu-24.04-desktop-amd64.iso')).toHaveCount(0);
		expect(seen).toEqual([]);
		expect(logins).toBe(0);
	});
});
