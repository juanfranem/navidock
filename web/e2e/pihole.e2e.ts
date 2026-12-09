import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Pi-hole integration against the real server (M14b1): a Pi-hole
// v6 is a local server this file starts, never the network. It signs in with a
// JSON body and a session header, like Pi-hole, answers 401 without the
// session and counts logins and logouts.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const PASSWORD = 'e2e-app-password-0123';
const SID = 'e2e-pihole-session-0123456789';
const testdata = path.join(import.meta.dirname, '../../internal/integration/pihole/testdata');
const bodies: Record<string, Buffer> = {
	'/api/stats/summary': readFileSync(path.join(testdata, 'summary.json')),
	'/api/dns/blocking': readFileSync(path.join(testdata, 'blocking-enabled.json')),
	'/api/history': readFileSync(path.join(testdata, 'history.json'))
};

let pihole: http.Server;
let base: string;
let logins = 0;
let logouts = 0;
let seen: { method: string; path: string; sid: string | undefined }[] = [];

test.beforeAll(async () => {
	pihole = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (url.pathname === '/api/auth' && req.method === 'POST') {
			let data = '';
			req.on('data', (c) => (data += c));
			req.on('end', () => {
				logins++;
				let given: unknown;
				try {
					given = (JSON.parse(data) as { password?: unknown }).password;
				} catch {
					given = undefined;
				}
				res.setHeader('Content-Type', 'application/json');
				if (given !== PASSWORD || req.headers['content-type'] !== 'application/json') {
					res.writeHead(401).end('{"error":{"key":"unauthorized","message":"Unauthorized"}}');
					return;
				}
				res
					.writeHead(200)
					.end(JSON.stringify({ session: { valid: true, sid: SID, validity: 300 } }));
			});
			return;
		}
		if (url.pathname === '/api/auth' && req.method === 'DELETE') {
			logouts++;
			res.writeHead(204).end();
			return;
		}
		const sid = req.headers['x-ftl-sid'];
		seen.push({ method: req.method ?? '', path: url.pathname, sid: sid as string | undefined });
		const body = bodies[url.pathname];
		if (sid !== SID) {
			res
				.writeHead(401, { 'Content-Type': 'application/json' })
				.end('{"error":{"key":"unauthorized","message":"Unauthorized"}}');
			return;
		}
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
	await new Promise<void>((resolve) => pihole.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(pihole.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => pihole.close(() => resolve()));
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
				sections: [{ id: 'sDns', title: 'DNS', span: 3, cards }]
			}
		]
	});
}

test.beforeEach(async ({ request }) => {
	seen = [];
	logins = 0;
	logouts = 0;
	await seed(request, board());
});

async function seedCards(request: Parameters<typeof seed>[0], password = PASSWORD) {
	const card = (id: string, type: string, h: number, extra = {}) => ({
		id,
		type,
		w: 2,
		h,
		options: { connection: 'cPi', ...extra }
	});
	await seed(
		request,
		board(
			[
				card('ps', 'pihole.summary', 3),
				card('pb', 'pihole.blocked', 2),
				card('pa', 'pihole.activity', 3)
			],
			[{ id: 'cPi', integration: 'pihole', name: 'Pi-hole', options: { url: base } }]
		)
	);
	const put = await request.put('/api/connections/cPi/secret', { data: { value: password } });
	expect(put.ok()).toBe(true);
}

test('a Pi-hole connection and its three cards', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Pi-hole server' });
	await form.getByLabel('Name', { exact: true }).fill('Pi-hole');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('Password or app password').fill(PASSWORD);
	// Over plain http the password goes unencrypted: the form says so.
	await expect(form).toContainText('The password will be sent unencrypted');
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	// The Test signed in once with the typed password and signed its session out.
	expect(logins).toBe(1);
	await expect.poll(() => logouts).toBe(1);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	for (const label of ['Pi-hole: summary', 'Pi-hole: blocked', 'Pi-hole: activity']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name: label })
			.click();
		await page
			.getByRole('dialog', { name: `New card: ${label}` })
			.getByRole('button', { name: 'Apply' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The password is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(text).not.toContain(SID);

	const counts = page.locator('[data-view="counts"]');
	await expect(counts.getByRole('heading')).toHaveText('Pi-hole: summary');
	await expect(counts.getByRole('term')).toHaveText([
		'Queries',
		'Blocked',
		'Cached',
		'Forwarded',
		'Unique domains',
		'Active clients',
		'On the blocklist'
	]);
	await expect(counts.getByRole('definition').first()).toHaveText(/18,342/);

	const gauge = page.locator('[data-view="gauge"]');
	await expect(gauge.getByRole('heading')).toHaveText('Pi-hole: blocked');
	await expect(gauge.getByRole('meter', { name: 'Blocked' })).toHaveAttribute(
		'aria-valuenow',
		'22'
	);

	const chart = page.locator('[data-view="chart"]');
	await expect(chart.getByRole('heading')).toHaveText('Pi-hole: activity');
	const series = chart.getByTestId('chart-series');
	await expect(series).toHaveCount(2);
	await expect(series.nth(0)).toContainText('Queries');
	await expect(series.nth(1)).toContainText('Blocked');

	// The three cards share one session: one login for all of them, and every
	// data request was a GET that carried it.
	expect(logins).toBe(2); // the Test's own, and the cards'
	expect(seen.length).toBeGreaterThan(3);
	for (const r of seen.slice(1)) {
		expect(r).toMatchObject({ method: 'GET', sid: SID });
	}
});

test('a wrong password shows the refusal and is not retried', async ({ page, request }) => {
	await seedCards(request, 'not-the-password');
	await page.goto('/');
	const counts = page.locator('[data-view="counts"]');
	await expect(counts).toContainText('The service refused the credentials');
	await page.reload();
	await expect(counts).toContainText('The service refused the credentials');
	expect(logins).toBe(1);
	expect(seen).toEqual([]);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the three cards follow the language', async ({ page, request }) => {
		await seedCards(request);
		await page.goto('/');
		const counts = page.locator('[data-view="counts"]');
		await expect(counts.getByRole('heading')).toHaveText('Pi-hole: resumen');
		await expect(counts.getByRole('term').first()).toHaveText('Consultas');
		const gauge = page.locator('[data-view="gauge"]');
		await expect(gauge.getByRole('meter', { name: 'Bloqueadas' })).toHaveAttribute(
			'aria-valuenow',
			'22'
		);
		const chart = page.locator('[data-view="chart"]');
		await expect(chart.getByTestId('chart-series').first()).toContainText('Consultas');
		expect(logins).toBe(1);
	});
});
