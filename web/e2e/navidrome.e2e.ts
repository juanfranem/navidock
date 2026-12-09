import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Navidrome cards against the real server (M19a2): the Subsonic API is
// served by a local server this file starts, never the network. It answers
// only GET requests whose u, s and t verify against the password (the host
// builds them; the password itself never travels).

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const USER = 'ana';
const PASSWORD = 'pa55-w0rd';
const testdata = path.join(import.meta.dirname, '../../internal/integration/navidrome/testdata');
const file = (name: string) => readFileSync(path.join(testdata, name));
const bodies: Record<string, Buffer> = {
	'/music/rest/getNowPlaying': file('now-playing.json'),
	'/music/rest/getScanStatus': file('scan-status.json'),
	'/music/rest/getArtists': file('artists.json'),
	'/music/rest/getAlbumList2': file('album-list.json')
};
const denied = file('error-credentials.json');

let navidrome: http.Server;
let base: string;
let seen: { method: string; path: string; query: URLSearchParams }[] = [];

test.beforeAll(async () => {
	navidrome = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, query: url.searchParams });
		const salt = url.searchParams.get('s') ?? '';
		const token = createHash('md5')
			.update(PASSWORD + salt)
			.digest('hex');
		const ok =
			url.searchParams.get('u') === USER &&
			url.searchParams.get('t') === token &&
			!url.searchParams.has('p');
		const body = ok ? bodies[url.pathname] : denied;
		if (req.method !== 'GET' || (body === undefined && url.pathname !== '/music/rest/ping')) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(ok ? (body ?? file('ping.json')) : denied);
	});
	await new Promise<void>((resolve) => navidrome.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(navidrome.address() as AddressInfo).port}/music`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => navidrome.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sMedia', title: 'Media', span: 4, cards: [] }]
				}
			]
		})
	);
});

test('a wrong Navidrome password is reported as a password, and http warns about it', async ({
	page
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page
		.getByRole('toolbar', { name: 'Edit mode' })
		.getByRole('button', { name: 'Connections' })
		.click();
	await page
		.getByRole('dialog', { name: 'Connections' })
		.getByRole('button', { name: '+ Add connection' })
		.click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Navidrome server' });
	await form.getByLabel('Name', { exact: true }).fill('Music');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('User name').fill(USER);
	await form.getByLabel('Password').fill('not-the-password');
	await expect(form.getByRole('note')).toContainText('The password will be sent unencrypted');
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('The service rejected the user name or password');
});

test('Navidrome cards: now playing, library and recently added', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Navidrome server' });
	await form.getByLabel('Name', { exact: true }).fill('Music');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('User name').fill(USER);
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of [
		'Navidrome: now playing',
		'Navidrome: library',
		'Navidrome: recently added'
	]) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name, exact: true })
			.click();
		await page
			.getByRole('dialog', { name: `New card: ${name}` })
			.getByRole('button', { name: 'Apply' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const playing = page.locator('[data-view="progress"]');
	await expect(playing).toContainText('Roygbiv');
	await expect(playing).toContainText('DSub');
	// User names stay out unless the card asks for them.
	await expect(playing).not.toContainText('luis');

	const lib = page.locator('[data-view="counts"]');
	await expect(lib.getByRole('term')).toHaveText(['Artists', 'Albums', 'Songs']);
	await expect(lib.getByRole('definition')).toHaveText(['3', '9', '8,421']);

	const recent = page.locator('[data-view="list"]');
	await expect(recent).toContainText('Music Has the Right to Children');
	await expect(recent.getByRole('link', { name: /Music Has the Right/ })).toHaveAttribute(
		'href',
		`${base}/app/#/album/al-1/show`
	);

	// The password is stored for the connection, not in the document, and
	// never goes on the wire: each request carries u, a salt and a token.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	const salts = new Set<string>();
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.query.get('u')).toBe(USER);
		expect(r.query.has('p')).toBe(false);
		expect(r.query.get('f')).toBe('json');
		salts.add(r.query.get('s') ?? '');
	}
	expect(salts.size).toBe(seen.length);
});
