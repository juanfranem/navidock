import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The merged DNS card (M18b, ADR 0072) against local fake Pi-hole and AdGuard
// Home servers, never the network. The fixtures are the ones of the Go tests.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const PH_PASSWORD = 'pihole-correct-horse';
const AG_USER = 'ana';
const AG_PASSWORD = 'adguard-correct-horse';
const SID = 'e2e-pihole-session-0123456789';
const BASIC = 'Basic ' + Buffer.from(`${AG_USER}:${AG_PASSWORD}`).toString('base64');
const dir = path.join(import.meta.dirname, '../../internal/integration');
const summary = readFileSync(path.join(dir, 'pihole/testdata/summary.json'));
const stats = readFileSync(path.join(dir, 'adguard/testdata/stats-hours.json'));

let ph: http.Server;
let ag: http.Server;
const base = { ph: '', ag: '' };
let agStatus = 200;
let logins = 0;

test.beforeAll(async () => {
	ph = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (url.pathname === '/api/auth' && req.method === 'POST') {
			logins++;
			let data = '';
			req.on('data', (c) => (data += c));
			req.on('end', () => {
				let password = '';
				try {
					password = (JSON.parse(data) as { password: string }).password;
				} catch {
					// not JSON
				}
				if (password !== PH_PASSWORD) {
					res.writeHead(401, { 'Content-Type': 'application/json' }).end('{}');
					return;
				}
				res.writeHead(200, { 'Content-Type': 'application/json' });
				res.end(JSON.stringify({ session: { valid: true, sid: SID, validity: 300 } }));
			});
			return;
		}
		if (url.pathname === '/api/auth') {
			res.writeHead(204).end();
		} else if (req.headers['x-ftl-sid'] !== SID) {
			res.writeHead(401).end('{}');
		} else if (url.pathname === '/api/stats/summary') {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(summary);
		} else {
			res.writeHead(404).end();
		}
	});
	ag = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (agStatus !== 200) {
			res.writeHead(agStatus).end('boom');
		} else if (req.headers.authorization !== BASIC) {
			res.writeHead(401).end();
		} else if (url.pathname === '/control/stats') {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(stats);
		} else {
			res.writeHead(404).end();
		}
	});
	for (const s of [ph, ag]) await new Promise<void>((resolve) => s.listen(0, '127.0.0.1', resolve));
	const port = (s: http.Server) => (s.address() as AddressInfo).port;
	base.ph = `http://127.0.0.1:${port(ph)}`;
	base.ag = `http://127.0.0.1:${port(ag)}`;
});

test.afterAll(async () => {
	for (const s of [ph, ag]) await new Promise<void>((resolve) => s.close(() => resolve()));
});

const connections = () => [
	{ id: 'cPh', integration: 'pihole', name: 'Pi-hole', options: { url: base.ph } },
	{
		id: 'cAg',
		integration: 'adguard',
		name: 'AdGuard',
		options: { url: base.ag, username: AG_USER }
	}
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
				sections: [{ id: 'sDns', title: 'DNS', span: 3, cards }]
			}
		]
	});
}

async function saveSecret(request: Parameters<typeof seed>[0], id: string, value: string) {
	const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
	expect(put.ok()).toBe(true);
}

test.beforeEach(async ({ request }) => {
	agStatus = 200;
	logins = 0;
	await seed(request, board());
	await saveSecret(request, 'cPh', PH_PASSWORD);
	await saveSecret(request, 'cAg', AG_PASSWORD);
});

const card = (extra: Record<string, unknown> = {}) => ({
	id: 'cDns',
	type: 'dns.summary',
	w: 2,
	h: 3,
	options: { pihole: 'cPh', adguard: 'cAg' },
	...extra
});

test('a DNS card added through the form shows the total and one row per server', async ({
	page,
	request
}) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'DNS (Pi-hole, AdGuard Home)', exact: true })
		.click();
	const form = page.getByRole('dialog', { name: 'New card: DNS (Pi-hole, AdGuard Home)' });
	// At least one server is needed.
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form.locator('.error')).toHaveText(['required', 'required']);
	await form.getByRole('combobox', { name: /^pi-hole/i }).selectOption({ label: 'Pi-hole' });
	await form.getByRole('combobox', { name: /^adguard/i }).selectOption({ label: 'AdGuard' });
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// What was stored: the two connection ids, no secret.
	const text = await (await request.get('/api/config')).text();
	for (const secret of [PH_PASSWORD, AG_PASSWORD]) expect(text).not.toContain(secret);
	const stored = JSON.parse(text) as { boards: { sections: { cards: unknown[] }[] }[] };
	expect(stored.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'dns.summary',
		options: { pihole: 'cPh', adguard: 'cAg' }
	});

	const view = page.locator('[data-view="list"]');
	await expect(view.getByRole('heading')).toHaveText(/DNS/);
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.nth(0)).toContainText('Total');
	await expect(rows.nth(0)).toContainText('30687 · 6490 · 21.1 %');
	await expect(rows.nth(1)).toContainText('Pi-hole');
	await expect(rows.nth(1)).toContainText('18342 · 4021 · 21.9 %');
	await expect(rows.nth(2)).toContainText('AdGuard Home');
	await expect(rows.nth(2)).toContainText('12345 · 2469 · 20.0 %');
});

test('the stat variant shows the summed share blocked, with one Pi-hole sign-in', async ({
	page,
	request
}) => {
	await seed(request, board([card({ w: 1, h: 1, variant: 'stat' })]));
	await page.goto('/');
	await expect(page.locator('.stat .value')).toHaveText('21.1');
	await expect(page.locator('.stat .unit')).toHaveText('%');
	expect(logins).toBe(1);
});

test('AdGuard down: the Pi-hole row stays, with one warning row for AdGuard', async ({
	page,
	request
}) => {
	await seed(request, board([card()]));
	await page.goto('/');
	const rows = page.locator('[data-view="list"]').getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(0);

	// AdGuard starts answering 500; saving the password again makes the card fetch again.
	agStatus = 500;
	await saveSecret(request, 'cAg', AG_PASSWORD);
	await page.reload();
	await expect(rows.nth(0)).toContainText('AdGuard Home did not answer');
	await expect(rows.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'Pi-hole' })).toHaveCount(1);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its warning row speak Spanish', async ({ page, request }) => {
		await seed(request, board([card()]));
		agStatus = 500;
		await saveSecret(request, 'cAg', AG_PASSWORD);
		await page.goto('/');
		const rows = page.locator('[data-view="list"]').getByRole('listitem');
		await expect(rows.nth(0)).toContainText('AdGuard Home no responde');
		await expect(rows.filter({ hasText: 'Pi-hole' })).toHaveCount(1);
	});

	test('the total row is translated', async ({ page, request }) => {
		await seed(request, board([card()]));
		await page.goto('/');
		await expect(page.locator('[data-view="list"]').getByRole('listitem').nth(0)).toContainText(
			'Total'
		);
	});
});
