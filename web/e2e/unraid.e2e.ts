import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Unraid integration against the real server (M7b): the Unraid
// GraphQL API is served by a local server this file starts, never the
// network. It answers only POSTed read queries that carry the key the host
// injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '7c1f0e2d9b8a4f6e5d3c2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e';
const testdata = path.join(import.meta.dirname, '../../internal/integration/unraid/testdata');
const array = readFileSync(path.join(testdata, 'array.json'));
const info = readFileSync(path.join(testdata, 'info.json'));
const docker = readFileSync(path.join(testdata, 'docker.json'));
const vms = readFileSync(path.join(testdata, 'vms.json'));
// Served under /off/graphql: a server with the VMs turned off.
const vmsDisabled = readFileSync(path.join(testdata, 'vms-disabled.json'));
// The M13b1 cards; /denied/graphql is a key without the SHARE permission.
const system = readFileSync(path.join(testdata, 'system.json'));
const load = readFileSync(path.join(testdata, 'load.json'));
const shares = readFileSync(path.join(testdata, 'shares.json'));
const sharesForbidden = readFileSync(path.join(testdata, 'shares-forbidden.json'));

let unraid: http.Server;
let base: string;
// What the local Unraid saw: method, path, key and the GraphQL body.
let seen: { method: string; path: string; key: string | undefined; body: string }[] = [];

test.beforeAll(async () => {
	unraid = http.createServer((req, res) => {
		const chunks: Buffer[] = [];
		req.on('data', (c: Buffer) => chunks.push(c));
		req.on('end', () => {
			const body = Buffer.concat(chunks).toString('utf8');
			const url = new URL(req.url ?? '/', 'http://localhost');
			const key = req.headers['x-api-key'] as string | undefined;
			seen.push({ method: req.method ?? '', path: url.pathname, key, body });
			if (key !== KEY) {
				res.writeHead(401).end();
				return;
			}
			const off = url.pathname === '/off/graphql';
			const denied = url.pathname === '/denied/graphql';
			if (req.method !== 'POST' || (url.pathname !== '/graphql' && !off && !denied)) {
				res.writeHead(404).end();
				return;
			}
			const { query } = JSON.parse(body) as { query: string };
			res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
			if (query.includes('shares')) res.end(denied ? sharesForbidden : shares);
			else if (query.includes('uptime')) res.end(system);
			else if (query.includes('metrics')) res.end(load);
			else if (query.includes('array')) res.end(array);
			else if (query.includes('docker')) res.end(docker);
			else if (query.includes('vms')) res.end(off ? vmsDisabled : vms);
			else res.end(info);
		});
	});
	await new Promise<void>((resolve) => unraid.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(unraid.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => unraid.close(() => resolve()));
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
					sections: [{ id: 'sServer', title: 'Server', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('an Unraid connection and an array card', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Unraid server' });
	await expect(form).toContainText(
		'unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"'
	);
	await expect(form).toContainText('Settings → Management Access → API Keys');
	await form.getByLabel('Name', { exact: true }).fill('Tower');
	await form.getByLabel('Server address').fill(`${base}/`);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Unraid server');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Unraid: array' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Unraid: array' });
	await expect(card.getByLabel('Unraid server')).toHaveValue(/.+/);
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	// The key is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(KEY);
	const saved = JSON.parse(text) as {
		connections: { id: string; integration: string }[];
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	const conn = saved.connections[0];
	expect(conn).toMatchObject({ integration: 'unraid' });
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'unraid.array',
		options: { connection: conn.id }
	});

	const view = page.locator('[data-view="status"]');
	const summary = view.getByTestId('status-summary');
	await expect(summary).toContainText('tower');
	// A disabled disk turns the started array into a warning.
	await expect(summary).toContainText('Warning');
	await expect(summary).toContainText('7.6 / 12 TB');
	await expect(summary.getByRole('meter', { name: 'tower' })).toHaveAttribute(
		'aria-valuenow',
		'63'
	);
	// parity, disk1–3, cache, cache2 (the empty slot disk4 is not shown).
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(6);
	await expect(rows.nth(0)).toContainText('parity');
	await expect(rows.nth(0)).toContainText('OK');
	await expect(rows.nth(0)).toContainText('36°C');
	await expect(rows.nth(1)).toContainText('3.1 / 4 TB');
	await expect(rows.nth(1)).toContainText('34°C');
	await expect(rows.nth(3)).toContainText('disk3');
	await expect(rows.nth(3)).toContainText('Error');
	await expect(rows.nth(5)).toContainText('cache2');
	await expect(rows.nth(5)).toContainText('Warning');
	await expect(view).not.toContainText('disk4');

	// Every request was a POSTed read query to /graphql with the injected key.
	expect(seen.length).toBeGreaterThanOrEqual(2);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'POST', path: '/graphql', key: KEY });
		expect((JSON.parse(r.body) as { query: string }).query).toMatch(/^query \{/);
		expect(r.body.toLowerCase()).not.toContain('mutation');
	}
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('states, sizes and temperatures follow the language', async ({ page, request }) => {
		const card = (id: string) => ({
			id,
			type: 'unraid.array',
			w: 2,
			h: 3,
			options: { connection: 'cTower' }
		});
		await seed(
			request,
			JSON.stringify({
				version: SCHEMA_VERSION,
				connections: [
					{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } }
				],
				boards: [
					{
						id: 'bHome',
						slug: 'home',
						title: 'Home',
						sections: [
							{ id: 'sServer', title: 'Server', span: 2, cards: [card('uArray')] },
							{ id: 'sList', title: 'List', span: 1, layout: 'list', cards: [card('uRow')] }
						]
					}
				]
			})
		);
		const put = await request.put('/api/connections/cTower/secret', { data: { value: KEY } });
		expect(put.ok()).toBe(true);

		await page.goto('/');
		const view = page.locator('[data-view="status"]').first();
		const summary = view.getByTestId('status-summary');
		await expect(summary).toContainText('Aviso');
		await expect(summary).toContainText('7,6 / 12 TB');
		await expect(view.getByRole('listitem').nth(1)).toContainText('34 °C');
		await expect(view.getByRole('listitem').nth(3)).toContainText('Error');
		await expect(view.getByRole('listitem').nth(0)).toContainText('Correcto');

		// In a list section the card shows its stat: used % of the array.
		const row = page.locator('[data-view="status"]').nth(1);
		await expect(row).toContainText('tower');
		await expect(row).toContainText('63');
		await expect(row).toContainText('%');
		await expect(row.getByRole('listitem')).toHaveCount(0);
	});
});

test('Docker containers and VMs cards (M7c)', async ({ page, request }) => {
	const card = (id: string, type: string, connection = 'cTower') => ({
		id,
		type,
		w: 2,
		h: 3,
		options: { connection }
	});
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } },
				{ id: 'cOff', integration: 'unraid', name: 'No VMs', options: { url: `${base}/off` } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sServer',
							title: 'Server',
							span: 2,
							cards: [
								card('uDocker', 'unraid.docker'),
								card('uVms', 'unraid.vms'),
								card('uOff', 'unraid.vms', 'cOff')
							]
						},
						{
							id: 'sList',
							title: 'List',
							span: 1,
							layout: 'list',
							cards: [card('uDockerRow', 'unraid.docker')]
						}
					]
				}
			]
		})
	);
	for (const id of ['cTower', 'cOff']) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value: KEY } });
		expect(put.ok()).toBe(true);
	}

	await page.goto('/');
	const views = page.locator('[data-view="status"]');
	await expect(views).toHaveCount(4);

	// Containers, sorted by name, with translated states and safe links.
	const containers = views.nth(0);
	await expect(containers.getByTestId('status-summary')).toContainText('tower');
	const rows = containers.getByRole('listitem');
	await expect(rows).toHaveCount(5);
	await expect(rows.nth(0)).toContainText('adguard');
	await expect(rows.nth(0)).toContainText('Paused');
	// javascript: is never a link.
	await expect(rows.nth(0).getByRole('link')).toHaveCount(0);
	await expect(rows.nth(1)).toContainText('Unknown');
	await expect(rows.nth(3).getByRole('link', { name: 'Plex-Media-Server' })).toHaveAttribute(
		'href',
		'http://192.168.1.10:32400/web'
	);
	// [IP]:[PORT:8989] resolves to the connection's own host.
	await expect(rows.nth(4)).toContainText('Stopped');
	await expect(rows.nth(4).getByRole('link', { name: 'sonarr' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:8989/'
	);

	const machines = views.nth(1).getByRole('listitem');
	await expect(machines).toHaveCount(5);
	await expect(machines.nth(0)).toContainText('debian-test');
	await expect(machines.nth(0)).toContainText('Error');
	await expect(machines.nth(3)).toContainText('Ubuntu');
	await expect(machines.nth(3)).toContainText('Stopped');
	await expect(machines.nth(4)).toContainText('Running');

	// VMs turned off: a stopped summary and no rows, not an error.
	const off = views.nth(2);
	await expect(off.getByTestId('status-summary')).toContainText('tower');
	await expect(off.getByTestId('status-summary')).toContainText('Stopped');
	await expect(off.getByRole('listitem')).toHaveCount(0);

	// In a list section the card shows its stat: running/total.
	await expect(views.nth(3)).toContainText('2/5');

	// Both cards are offered in the add-card dialog.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).first().click();
	const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
	await expect(kinds.getByRole('button', { name: 'Unraid: Docker containers' })).toBeVisible();
	await expect(kinds.getByRole('button', { name: 'Unraid: virtual machines' })).toBeVisible();

	expect(seen.length).toBeGreaterThanOrEqual(3);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'POST', key: KEY });
		expect(['/graphql', '/off/graphql']).toContain(r.path);
		expect((JSON.parse(r.body) as { query: string }).query).toMatch(/^query \{/);
		expect(r.body.toLowerCase()).not.toContain('mutation');
	}
});

test('system, load and shares cards, and a missing permission (M13b1)', async ({
	page,
	request
}) => {
	const card = (id: string, type: string, h: number, connection = 'cTower') => ({
		id,
		type,
		w: 2,
		h,
		options: { connection }
	});
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } },
				{ id: 'cDenied', integration: 'unraid', name: 'Denied', options: { url: `${base}/denied` } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sServer',
							title: 'Server',
							span: 2,
							cards: [
								card('uSystem', 'unraid.system', 3),
								card('uLoad', 'unraid.load', 2),
								card('uShares', 'unraid.shares', 3),
								card('uDenied', 'unraid.shares', 3, 'cDenied')
							]
						}
					]
				}
			]
		})
	);
	for (const id of ['cTower', 'cDenied']) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value: KEY } });
		expect(put.ok()).toBe(true);
	}

	await page.goto('/');

	// Meters: CPU 37 %, memory 75 % with 25.8 GB in the middle, and the uptime
	// counted from the boot time the fake server sent.
	const gauges = page.locator('[data-view="gauge"]').first().getByTestId('gauge');
	await expect(gauges).toHaveCount(2);
	await expect(gauges.nth(0)).toHaveAttribute('aria-label', 'CPU');
	await expect(gauges.nth(0)).toHaveAttribute('aria-valuenow', '37');
	await expect(gauges.nth(1)).toHaveAttribute('aria-label', 'Memory');
	await expect(gauges.nth(1)).toHaveAttribute('aria-valuenow', '75');
	await expect(gauges.nth(1)).toContainText('25.8');
	await expect(page.getByTestId('gauge-uptime')).toContainText(/^\s*Up for \d+ days\s*$/);
	await expect(page.getByTestId('gauge-uptime')).toHaveAttribute('title', /2026/);

	// The history: two lines with one point each (nobody has looked before).
	const chart = page.locator('[data-view="chart"]');
	await expect(chart).toBeVisible();
	await expect(chart).toContainText('CPU');
	await expect(chart).toContainText('Memory');

	// Shares, sorted by name, with their used space.
	const rows = page.locator('[data-view="status"]').first().getByRole('listitem');
	await expect(rows).toHaveCount(3);
	await expect(rows.nth(0)).toContainText('Appdata');
	await expect(rows.nth(0)).toContainText('3.1 / 4.1 MB');
	await expect(rows.nth(2)).toContainText('media');

	// A key without SHARE:READ_ANY: the card names the permission.
	const denied = page.getByTestId('integration-error');
	await expect(denied).toHaveCount(1);
	await expect(denied).toContainText('The key is missing the permission SHARE:READ_ANY');
	await expect(denied.locator('code')).toHaveText('SHARE:READ_ANY');

	for (const r of seen) {
		expect(r).toMatchObject({ method: 'POST', key: KEY });
		expect((JSON.parse(r.body) as { query: string }).query).toMatch(/^query \{/);
		expect(r.body.toLowerCase()).not.toContain('mutation');
	}
});

test.describe('with login on', () => {
	const USER = 'admin';
	const PASSWORD = 'password1';

	test.afterEach(async ({ page }) => {
		const body = { enabled: false, guestView: false };
		let res = await page.request.put('/api/auth/settings', { data: body });
		if (res.status() === 401) {
			await page.request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
			res = await page.request.put('/api/auth/settings', { data: body });
		}
		expect(res.ok()).toBe(true);
	});

	test('guests get no shares card and Unraid sees no shares request', async ({ page, request }) => {
		await seed(
			request,
			JSON.stringify({
				version: SCHEMA_VERSION,
				connections: [
					{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } }
				],
				boards: [
					{
						id: 'bHome',
						slug: 'home',
						title: 'Home',
						sections: [
							{
								id: 'sServer',
								title: 'Server',
								span: 2,
								cards: [
									{
										id: 'uShares',
										type: 'unraid.shares',
										w: 2,
										h: 3,
										options: { connection: 'cTower' }
									},
									{
										id: 'uSystem',
										type: 'unraid.system',
										w: 2,
										h: 3,
										options: { connection: 'cTower' }
									}
								]
							}
						]
					}
				]
			})
		);
		const put = await request.put('/api/connections/cTower/secret', { data: { value: KEY } });
		expect(put.ok()).toBe(true);
		const res = await page.request.put('/api/auth/settings', {
			data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
		});
		expect(res.ok()).toBe(true);

		// Signed in (the settings call signs this cookie jar in): the names show.
		await page.goto('/');
		await expect(page.locator('[data-view="status"]').getByRole('listitem')).toHaveCount(3);

		await page.context().clearCookies();
		seen = [];
		await page.reload();
		await expect(page.getByText('Sign in to see this card')).toBeVisible();
		await expect(page.getByTestId('gauge').first()).toBeVisible();
		await expect(page.getByText('Appdata')).toHaveCount(0);
		const values = await (await page.request.get('/api/values?cards=uShares')).text();
		expect(values).toContain('sign_in_required');
		expect(values).not.toContain('Appdata');
		expect(seen.filter((r) => r.body.includes('shares'))).toEqual([]);
	});
});
