import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext, Page, Route } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// Home Assistant toggles and actions (M6b, ADR 0043). The UI is checked with
// intercepted /api/values and action routes; the whole flow runs against the
// real server and a local Home Assistant this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A made-up long-lived access token.
const TOKEN = 'eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay1hY3Rpb25zIn0.bm90LWEtcmVhbC10b2tlbg';
const USER = 'admin';
const PASSWORD = 'password1';

type Call = { method: string; path: string; auth?: string; type?: string; body: string };
let ha: http.Server;
let base: string;
let calls: Call[] = [];
let states: Record<string, { state: string; name: string }> = {};

function resetStates() {
	states = {
		'light.kitchen': { state: 'on', name: 'Kitchen' },
		'script.backup': { state: 'off', name: 'Backup' }
	};
}

test.beforeAll(async () => {
	ha = http.createServer((req, res) => {
		let body = '';
		req.on('data', (c: Buffer) => (body += c.toString()));
		req.on('end', () => {
			const url = new URL(req.url ?? '/', 'http://localhost');
			const call = {
				method: req.method ?? '',
				path: url.pathname,
				auth: req.headers.authorization,
				type: req.headers['content-type'],
				body
			};
			calls.push(call);
			if (req.headers.authorization !== `Bearer ${TOKEN}`) {
				res.writeHead(401).end('{"message":"Unauthorized"}');
				return;
			}
			const id = url.pathname.startsWith('/api/states/') ? url.pathname.slice(12) : '';
			if (req.method === 'GET' && states[id]) {
				res.writeHead(200, { 'Content-Type': 'application/json' });
				res.end(
					JSON.stringify({
						entity_id: id,
						state: states[id].state,
						attributes: { friendly_name: states[id].name },
						last_changed: '2026-12-07T09:00:00+00:00'
					})
				);
				return;
			}
			const svc = /^\/api\/services\/([a-z_]+)\/([a-z_]+)$/.exec(url.pathname);
			if (req.method === 'POST' && svc) {
				const target = (JSON.parse(body) as { entity_id: string }).entity_id;
				if (states[target] && svc[2] === 'turn_off') states[target].state = 'off';
				if (states[target] && svc[2] === 'turn_on' && svc[1] !== 'script')
					states[target].state = 'on';
				res.writeHead(200, { 'Content-Type': 'application/json' }).end('[]');
				return;
			}
			res.writeHead(404).end('{"message":"Entity not found."}');
		});
	});
	await new Promise<void>((resolve) => ha.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(ha.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => ha.close(() => resolve()));
});

/** Turns login off through the API, signing in first if needed. */
async function loginOff(request: APIRequestContext) {
	const body = { enabled: false, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', { data: body });
	}
	if (!res.ok()) throw new Error(`turning login off failed: ${res.status()}`);
}

test.beforeEach(async ({ request }) => {
	await loginOff(request);
});

test.afterEach(async ({ request }) => {
	await loginOff(request);
});

const entityCard = (id: string, extra: Record<string, unknown> = {}) => ({
	id,
	type: 'homeassistant.entities',
	w: 2,
	h: 2,
	options: { connection: 'cHome', entities: ['light.kitchen'] },
	...extra
});

/** A board with an entities card, a stat card and one in a list section. */
async function seedCards(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cHome', integration: 'homeassistant', name: 'Home', options: { url: base } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sHome',
							title: 'House',
							span: 2,
							cards: [entityCard('hList'), entityCard('hStat', { w: 1, h: 1, variant: 'stat' })]
						},
						{ id: 'sRows', title: 'Rows', span: 1, layout: 'list', cards: [entityCard('hRow')] }
					]
				}
			]
		})
	);
}

const kitchen = (on: boolean) => ({
	id: 'light.kitchen',
	name: 'Kitchen',
	status: 'ok',
	kind: 'toggle',
	on,
	stateKey: on ? 'on' : 'off',
	icon: 'light'
});
const otherRows = [
	{
		id: 'switch.coffee_maker',
		name: 'Coffee maker',
		status: 'unavailable',
		kind: 'toggle',
		icon: 'switch'
	},
	{
		id: 'scene.evening',
		name: 'Evening',
		status: 'ok',
		kind: 'sensor',
		state: '2026-12-07T09:00:00+00:00',
		icon: 'generic'
	},
	{
		id: 'script.backup',
		name: 'Backup',
		status: 'ok',
		kind: 'sensor',
		state: 'off',
		icon: 'generic'
	},
	{
		id: 'button.doorbell',
		name: 'Doorbell',
		status: 'ok',
		kind: 'sensor',
		state: 'unknown',
		icon: 'generic'
	},
	{
		id: 'sensor.temp',
		name: 'Temperature',
		status: 'ok',
		kind: 'sensor',
		state: '21.5',
		unit: '°C',
		icon: 'temperature'
	},
	{ id: 'sensor.gone', name: 'sensor.gone', status: 'not_found', kind: 'sensor', icon: 'generic' }
];
const TOGGLE = ['toggle', 'turn_on', 'turn_off'];
const allActions = {
	'light.kitchen': TOGGLE,
	'switch.coffee_maker': TOGGLE,
	'scene.evening': ['activate'],
	'script.backup': ['run'],
	'button.doorbell': ['press'],
	'sensor.gone': ['press']
};

const entry = (on: boolean, withActions = true) => ({
	value: {
		data: { items: [kitchen(on), ...otherRows] },
		stat: { value: '21.5', unit: '°C', label: 'Temperature' }
	},
	fetchedAt: '2026-12-07T10:00:00Z',
	stale: false,
	error: null,
	...(withActions ? { actions: allActions } : {})
});

async function routeValues(page: Page, withActions = true) {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		await route.fulfill({
			json: Object.fromEntries(ids.map((id) => [id, entry(true, withActions)]))
		});
	});
}

test('entities rows with actions get a switch and buttons', async ({ page, request }) => {
	await seedCards(request);
	await routeValues(page);
	const posts: unknown[] = [];
	let answer: (route: Route) => Promise<void> = async () => {};
	let release!: () => void;
	await page.route('**/api/cards/*/action', async (route) => {
		posts.push(route.request().postDataJSON());
		await answer(route);
	});
	await page.goto('/');

	const view = page.locator('[data-view="entities"]').first();
	const items = view.getByTestId('entity');
	await expect(items).toHaveCount(7);
	const sw = view.getByRole('switch', { name: 'Kitchen' });
	await expect(sw).toHaveAttribute('aria-checked', 'true');
	// Unavailable and missing rows, and rows without actions, have no controls.
	await expect(view.getByRole('switch')).toHaveCount(1);
	await expect(items.nth(1).getByRole('button')).toHaveCount(0);
	await expect(items.nth(5).getByRole('button')).toHaveCount(0);
	await expect(items.nth(6).getByRole('button')).toHaveCount(0);
	await expect(items.nth(2).getByRole('button', { name: 'Activate Evening' })).toHaveText(
		'Activate'
	);
	await expect(items.nth(3).getByRole('button', { name: 'Run Backup' })).toHaveText('Run');
	await expect(items.nth(4).getByRole('button', { name: 'Press Doorbell' })).toHaveText('Press');
	// The stat variant and the list section show no controls.
	for (const n of [1, 2]) {
		const other = page.locator('[data-view="entities"]').nth(n);
		await expect(other.getByRole('button')).toHaveCount(0);
		await expect(other.getByRole('switch')).toHaveCount(0);
	}

	// Clicking an on light sends turn_off; busy until the answer, then its result.
	answer = (route) =>
		new Promise<void>((resolve) => {
			release = () => {
				void route.fulfill({ json: { ok: true, result: entry(false) } }).then(resolve);
			};
		});
	await sw.click();
	await expect.poll(() => posts.length).toBe(1);
	expect(posts[0]).toEqual({ target: 'light.kitchen', action: 'turn_off' });
	await expect(sw).toHaveAttribute('aria-busy', 'true');
	await expect(sw).toBeDisabled();
	await expect(items.nth(3).getByRole('button')).toBeDisabled();
	release();
	await expect(sw).toHaveAttribute('aria-checked', 'false');
	await expect(sw).toHaveAttribute('aria-busy', 'false');
	// Every control of the card stays disabled for a second after the answer.
	await expect(items.nth(3).getByRole('button')).toBeDisabled();
	await expect(items.nth(3).getByRole('button')).toBeEnabled({ timeout: 3000 });
	await expect(sw).toBeEnabled();

	// An upstream refusal and the rate limit show their texts under the row.
	answer = (route) =>
		route.fulfill({ json: { ok: false, error: { code: 'upstream_unauthorized' } } });
	await items.nth(3).getByRole('button').click();
	await expect(items.nth(3).getByRole('alert')).toHaveText('The service refused the credentials');
	await expect(page.getByTestId('toasts-error')).toContainText(
		'The service refused the credentials'
	);
	expect(posts[1]).toEqual({ target: 'script.backup', action: 'run' });
	answer = (route) =>
		route.fulfill({
			status: 429,
			headers: { 'Retry-After': '1' },
			json: { error: 'rate_limited' }
		});
	await expect(items.nth(4).getByRole('button')).toBeEnabled({ timeout: 3000 });
	await items.nth(4).getByRole('button').click();
	await expect(items.nth(4).getByRole('alert')).toHaveText('Too fast, try again in a second');
	await expect(items.nth(3).getByRole('alert')).toHaveCount(0);

	// Keyboard: the switch is reachable and Space sends the action for its state.
	answer = (route) => route.fulfill({ json: { ok: true } });
	await expect(sw).toBeEnabled({ timeout: 3000 });
	await sw.focus();
	await page.keyboard.press('Space');
	await expect.poll(() => posts.length).toBe(4);
	expect(posts[3]).toEqual({ target: 'light.kitchen', action: 'turn_on' });
	// The focus stays on the switch through the request and the cool-down,
	// and a second Space meanwhile sends nothing.
	await expect(sw).toHaveAttribute('aria-disabled', 'true');
	await expect(sw).toBeFocused();
	await page.keyboard.press('Space');
	await expect(sw).toBeEnabled({ timeout: 3000 });
	await expect(sw).toBeFocused();
	expect(posts).toHaveLength(4);
	// The switch's touch target is at least 24 × 24 px.
	const target = await sw.evaluate((el) => {
		const r = getComputedStyle(el, '::before');
		const box = el.getBoundingClientRect();
		return {
			w: box.width - parseFloat(r.left) - parseFloat(r.right),
			h: box.height - parseFloat(r.top) - parseFloat(r.bottom)
		};
	});
	expect(target.w).toBeGreaterThanOrEqual(24);
	expect(target.h).toBeGreaterThanOrEqual(24);

	// Edit mode shows no controls.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	await expect(page.getByRole('switch')).toHaveCount(0);
	await expect(page.getByTestId('entity-action')).toHaveCount(0);
});

test('a values entry without actions renders the read-only card', async ({ page, request }) => {
	await seedCards(request);
	await routeValues(page, false);
	await page.goto('/');
	const view = page.locator('[data-view="entities"]').first();
	await expect(view.getByTestId('entity')).toHaveCount(7);
	await expect(view.getByTestId('entity-pill')).toHaveCount(1);
	await expect(view.getByRole('button')).toHaveCount(0);
	await expect(view.getByRole('switch')).toHaveCount(0);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('action buttons and errors follow the language', async ({ page, request }) => {
		await seedCards(request);
		await routeValues(page);
		await page.route('**/api/cards/*/action', (route) =>
			route.fulfill({ status: 429, json: { error: 'rate_limited' } })
		);
		await page.goto('/');
		const items = page.locator('[data-view="entities"]').first().getByTestId('entity');
		await expect(items.nth(2).getByRole('button', { name: 'Activar Evening' })).toHaveText(
			'Activar'
		);
		await expect(items.nth(3).getByRole('button')).toHaveText('Ejecutar');
		await expect(items.nth(4).getByRole('button')).toHaveText('Pulsar');
		await items.nth(3).getByRole('button').click();
		await expect(items.nth(3).getByRole('alert')).toHaveText(
			'Demasiado rápido, inténtalo en un segundo'
		);
	});
});

/** Seeds a card on the local Home Assistant with its token saved. */
async function seedLive(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cHome', integration: 'homeassistant', name: 'Home', options: { url: base } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sHome',
							title: 'House',
							span: 2,
							cards: [
								entityCard('hLive', {
									options: { connection: 'cHome', entities: ['light.kitchen', 'script.backup'] }
								})
							]
						}
					]
				}
			]
		})
	);
	const res = await request.put('/api/connections/cHome/secret', { data: { value: TOKEN } });
	expect(res.status()).toBe(200);
}

test('switching a light and running a script on a local Home Assistant', async ({
	page,
	request
}) => {
	resetStates();
	await seedLive(request);
	calls = [];
	await page.goto('/');
	const view = page.locator('[data-view="entities"]').first();
	const sw = view.getByRole('switch', { name: 'Kitchen' });
	await expect(sw).toHaveAttribute('aria-checked', 'true');
	await sw.click();
	await expect(sw).toHaveAttribute('aria-checked', 'false');
	const run = view.getByRole('button', { name: 'Run Backup' });
	await expect(run).toBeEnabled({ timeout: 3000 });
	await run.click();
	await expect.poll(() => calls.filter((c) => c.method === 'POST').length).toBe(2);

	const posts = calls.filter((c) => c.method === 'POST');
	expect(posts).toEqual([
		{
			method: 'POST',
			path: '/api/services/light/turn_off',
			auth: `Bearer ${TOKEN}`,
			type: 'application/json',
			body: '{"entity_id":"light.kitchen"}'
		},
		{
			method: 'POST',
			path: '/api/services/script/turn_on',
			auth: `Bearer ${TOKEN}`,
			type: 'application/json',
			body: '{"entity_id":"script.backup"}'
		}
	]);
	for (const c of calls) expect(c.auth).toBe(`Bearer ${TOKEN}`);
});

test('guests see no controls and cannot act', async ({ page, request }) => {
	resetStates();
	await seedLive(request);
	// Login on with guest view, through the API context only: the page stays a guest.
	const on = await request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	if (on.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		const again = await request.put('/api/auth/settings', {
			data: { enabled: true, guestView: true }
		});
		expect(again.ok()).toBe(true);
	} else {
		expect(on.ok()).toBe(true);
	}
	calls = [];
	await page.goto('/');
	const view = page.locator('[data-view="entities"]').first();
	await expect(view.getByTestId('entity')).toHaveCount(2);
	await expect(view.getByTestId('entity-pill')).toHaveCount(1);
	await expect(view.getByRole('switch')).toHaveCount(0);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/hLive/action', {
		data: { target: 'light.kitchen', action: 'turn_off' }
	});
	expect([401, 403]).toContain(res.status());
	expect(calls.filter((c) => c.method === 'POST')).toEqual([]);
});
