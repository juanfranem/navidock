import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext, Page, Route } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// Starting and stopping Unraid containers and VMs (M7d, ADR 0043). The UI is
// checked with intercepted /api/values and action routes; the whole flow runs
// against the real server and a local fake Unraid GraphQL API this file
// starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b';
const USER = 'admin';
const PASSWORD = 'password1';
const PREFIX = '4f1c9e2b7a6d:';
const SONARR = `${PREFIX}5b0e8a3c1d2f4e6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b`;
const PLEX = `${PREFIX}9d4c3b2a1f0e9d8c7b6a5f4e3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c`;

type Seen = { path: string; key?: string; query: string; variables?: unknown };
let unraid: http.Server;
let base: string;
let seen: Seen[] = [];
let containers: Record<string, { name: string; state: string }> = {};

function resetContainers() {
	containers = {
		[SONARR]: { name: 'sonarr', state: 'EXITED' },
		[PLEX]: { name: 'plex', state: 'RUNNING' }
	};
}

test.beforeAll(async () => {
	unraid = http.createServer((req, res) => {
		let body = '';
		req.on('data', (c: Buffer) => (body += c.toString()));
		req.on('end', () => {
			const { query, variables } = JSON.parse(body || '{}') as {
				query: string;
				variables?: { id?: string };
			};
			const key = req.headers['x-api-key'] as string | undefined;
			seen.push({ path: req.url ?? '', key, query, variables });
			if (key !== KEY) {
				res.writeHead(401).end();
				return;
			}
			res.writeHead(200, { 'Content-Type': 'application/json' });
			const op = /^mutation \(\$id: PrefixedID!\) \{ docker \{ (start|stop)\(id: \$id\)/.exec(
				query
			);
			if (op) {
				const c = variables?.id ? containers[variables.id] : undefined;
				if (!c) {
					res.end(JSON.stringify({ errors: [{ message: 'No such container' }], data: null }));
					return;
				}
				c.state = op[1] === 'start' ? 'RUNNING' : 'EXITED';
				res.end(JSON.stringify({ data: { docker: { [op[1]]: { id: variables?.id } } } }));
				return;
			}
			res.end(
				JSON.stringify({
					data: {
						docker: {
							containers: Object.entries(containers).map(([id, c]) => ({
								id,
								names: [`/${c.name}`],
								state: c.state,
								webUiUrl: ''
							}))
						},
						info: { os: { hostname: 'tower' } }
					}
				})
			);
		});
	});
	await new Promise<void>((resolve) => unraid.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(unraid.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => unraid.close(() => resolve()));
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

/** Turns login on (with guest view or not) through request. */
async function loginOn(request: APIRequestContext, guestView: boolean) {
	const on = await request.put('/api/auth/settings', {
		data: { enabled: true, guestView, admin: { username: USER, password: PASSWORD } }
	});
	if (on.ok()) return;
	await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
	const again = await request.put('/api/auth/settings', { data: { enabled: true, guestView } });
	if (!again.ok()) throw new Error(`turning login on failed: ${again.status()}`);
}

test.beforeEach(async ({ request }) => {
	await loginOff(request);
});

test.afterEach(async ({ request }) => {
	await loginOff(request);
});

const card = (id: string, type: string, extra: Record<string, unknown> = {}) => ({
	id,
	type,
	w: 2,
	h: 3,
	options: { connection: 'cTower' },
	...extra
});

/** A board with Unraid cards on the given connection URL. */
async function seedCards(request: APIRequestContext, url: string) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url } }],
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
								card('uVms', 'unraid.vms'),
								card('uStat', 'unraid.vms', { w: 1, h: 1, variant: 'stat' })
							]
						},
						{
							id: 'sRows',
							title: 'Rows',
							span: 1,
							layout: 'list',
							cards: [card('uRow', 'unraid.vms')]
						}
					]
				}
			]
		})
	);
}

const VM = {
	win: `${PREFIX}0b7e3c1a-2d4f-4e6a-8b9c-0d1e2f3a4b5c`,
	ubuntu: `${PREFIX}2d9a5e3c-4f6b-4a8c-8d1e-2f3a4b5c6d7e`,
	mac: `${PREFIX}3e0b6f4d-5a7c-4b9d-9e2f-3a4b5c6d7e8f`
};

const vmEntry = (winState: string, withActions = true) => ({
	value: {
		data: {
			summary: { name: 'tower', state: 'ok' },
			items: [
				{ id: VM.mac, name: 'macOS', state: 'paused' },
				{ id: VM.ubuntu, name: 'Ubuntu', state: 'stopped' },
				{ id: VM.win, name: 'Windows 11', state: winState }
			]
		},
		stat: { value: winState === 'running' ? '1/3' : '0/3', label: 'tower' }
	},
	fetchedAt: '2026-12-08T10:00:00Z',
	stale: false,
	error: null,
	...(withActions
		? {
				actions:
					winState === 'running'
						? { [VM.ubuntu]: ['start'], [VM.win]: ['stop'] }
						: { [VM.ubuntu]: ['start'], [VM.win]: ['start'] }
			}
		: {})
});

async function routeValues(page: Page, withActions = true) {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		await route.fulfill({
			json: Object.fromEntries(ids.map((id) => [id, vmEntry('running', withActions)]))
		});
	});
}

test('status rows with actions get buttons, stop asks first', async ({ page, request }) => {
	await seedCards(request, base);
	await routeValues(page);
	const posts: unknown[] = [];
	let answer: (route: Route) => Promise<void> = (route) => route.fulfill({ json: { ok: true } });
	let release!: () => void;
	await page.route('**/api/cards/*/action', async (route) => {
		posts.push(route.request().postDataJSON());
		await answer(route);
	});
	await page.goto('/');

	const view = page.locator('[data-view="status"]').first();
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(3);
	// A paused row has no actions; the others show theirs in a fixed order.
	await expect(rows.nth(0).getByRole('button')).toHaveCount(0);
	await expect(rows.nth(1).getByRole('button')).toHaveText(['Start']);
	await expect(rows.nth(2).getByRole('button')).toHaveText(['Stop']);
	await expect(rows.nth(2).getByRole('button', { name: 'Stop Windows 11' })).toBeVisible();
	// The stat variant and the list section show their value but no controls:
	// the only action buttons on the page are the full card's two.
	await expect(page.locator('[data-view="status"]').nth(1)).toContainText('1/3');
	await expect(page.locator('[data-view="status"]').nth(2)).toContainText('1/3');
	await expect(page.getByTestId('status-action')).toHaveCount(2);

	// Stop asks first, says what Unraid does and focuses Cancel; Cancel and
	// Escape send nothing.
	const dialog = page.getByRole('dialog', { name: 'Stop Windows 11?' });
	await rows.nth(2).getByRole('button', { name: 'Stop Windows 11' }).click();
	await expect(dialog).toBeVisible();
	await expect(dialog).toHaveAccessibleDescription(
		'Unraid asks the VM to shut down and forces it off if it is still running after about 10 seconds.'
	);
	await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused();
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();
	await rows.nth(2).getByRole('button', { name: 'Stop Windows 11' }).click();
	await expect(dialog).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(dialog).toBeHidden();
	expect(posts).toEqual([]);

	// Confirming sends the stop; busy until the answer, then its result.
	answer = (route) =>
		new Promise<void>((resolve) => {
			release = () => {
				void route.fulfill({ json: { ok: true, result: vmEntry('stopped') } }).then(resolve);
			};
		});
	const stop = rows.nth(2).getByRole('button', { name: 'Stop Windows 11' });
	await stop.click();
	await dialog.getByRole('button', { name: 'Stop', exact: true }).click();
	await expect.poll(() => posts.length).toBe(1);
	expect(posts[0]).toEqual({ target: VM.win, action: 'stop' });
	await expect(stop).toHaveAttribute('aria-busy', 'true');
	await expect(rows.nth(1).getByRole('button')).toHaveAttribute('aria-disabled', 'true');
	release();
	await expect(rows.nth(2)).toContainText('Stopped');
	await expect(rows.nth(2).getByRole('button')).toHaveText(['Start']);
	// Every control of the card stays disabled for a second after the answer.
	await expect(rows.nth(1).getByRole('button')).toHaveAttribute('aria-disabled', 'true');
	await expect(rows.nth(1).getByRole('button')).toHaveAttribute('aria-disabled', 'false', {
		timeout: 3000
	});

	// Start needs no confirmation; an error shows under its row.
	answer = (route) =>
		route.fulfill({ json: { ok: false, error: { code: 'upstream_unauthorized' } } });
	await rows.nth(1).getByRole('button', { name: 'Start Ubuntu' }).click();
	await expect(rows.nth(1).getByRole('alert')).toHaveText('The service refused the credentials');
	expect(posts[1]).toEqual({ target: VM.ubuntu, action: 'start' });
	await expect(page.getByRole('dialog')).toHaveCount(0);

	// Edit mode shows no controls.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	await expect(page.getByTestId('status-action')).toHaveCount(0);
});

test('stopping by keyboard keeps the focus in the row', async ({ page, request }) => {
	await seedCards(request, base);
	await routeValues(page);
	await page.route('**/api/cards/*/action', (route) =>
		route.fulfill({ json: { ok: true, result: vmEntry('stopped') } })
	);
	await page.goto('/');
	const rows = page.locator('[data-view="status"]').first().getByRole('listitem');
	const button = rows.nth(2).getByTestId('status-action');
	await expect(button).toHaveText('Stop');
	await button.focus();
	await page.keyboard.press('Enter');
	const dialog = page.getByRole('dialog', { name: 'Stop Windows 11?' });
	await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused();
	await page.keyboard.press('Tab');
	await expect(dialog.getByRole('button', { name: 'Stop', exact: true })).toBeFocused();
	await page.keyboard.press('Enter');
	// The row's button turns into Start and keeps the focus.
	await expect(button).toHaveText('Start');
	await expect(button).toBeFocused();
});

test('a values entry without actions has no buttons', async ({ page, request }) => {
	await seedCards(request, base);
	await routeValues(page, false);
	await page.goto('/');
	const view = page.locator('[data-view="status"]').first();
	await expect(view.getByRole('listitem')).toHaveCount(3);
	await expect(view.getByRole('button')).toHaveCount(0);
	await expect(page.getByTestId('status-action')).toHaveCount(0);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('buttons and the confirmation follow the language', async ({ page, request }) => {
		await seedCards(request, base);
		await routeValues(page);
		await page.goto('/');
		const rows = page.locator('[data-view="status"]').first().getByRole('listitem');
		await expect(rows.nth(1).getByRole('button')).toHaveText(['Iniciar']);
		await expect(rows.nth(2).getByRole('button')).toHaveText(['Detener']);
		await rows.nth(2).getByRole('button', { name: 'Detener Windows 11' }).click();
		const dialog = page.getByRole('dialog', { name: '¿Detener Windows 11?' });
		await expect(dialog.getByRole('button')).toHaveText(['Cancelar', 'Detener']);
		await expect(dialog).toHaveAccessibleDescription(
			'Unraid pide a la máquina virtual que se apague y la fuerza a apagarse si sigue en marcha tras unos 10 segundos.'
		);
	});
});

/** Seeds a containers card on the local Unraid with its key saved. */
async function seedLive(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [{ id: 'cTower', integration: 'unraid', name: 'Tower', options: { url: base } }],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{ id: 'sServer', title: 'Server', span: 2, cards: [card('uDocker', 'unraid.docker')] }
					]
				}
			]
		})
	);
	const res = await request.put('/api/connections/cTower/secret', { data: { value: KEY } });
	expect(res.status()).toBe(200);
}

const mutations = () => seen.filter((s) => s.query.startsWith('mutation'));

test('a signed-in user starts and stops containers on a local Unraid', async ({
	page,
	request
}) => {
	resetContainers();
	await seedLive(request);
	// Login on, and the page's own context signed in.
	await loginOn(page.request, false);
	const login = await page.request.post('/api/auth/login', {
		data: { username: USER, password: PASSWORD }
	});
	expect(login.ok()).toBe(true);
	seen = [];
	await page.goto('/');

	const rows = page.locator('[data-view="status"]').first().getByRole('listitem');
	await expect(rows).toHaveCount(2);
	await expect(rows.nth(1)).toContainText('Stopped');
	await rows.nth(1).getByRole('button', { name: 'Start sonarr' }).click();
	await expect(rows.nth(1)).toContainText('Running');
	expect(mutations()).toEqual([
		{
			path: '/graphql',
			key: KEY,
			query: 'mutation ($id: PrefixedID!) { docker { start(id: $id) { id } } }',
			variables: { id: SONARR }
		}
	]);

	// Stop asks first: Cancel sends nothing, confirming sends one stop.
	const stop = rows.nth(0).getByRole('button', { name: 'Stop plex' });
	await expect(stop).toHaveAttribute('aria-disabled', 'false', { timeout: 3000 });
	await stop.click();
	const dialog = page.getByRole('dialog', { name: 'Stop plex?' });
	await expect(dialog).toHaveAccessibleDescription(
		'Docker gives the container 10 seconds to stop, then kills it.'
	);
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	expect(mutations()).toHaveLength(1);
	await stop.click();
	await dialog.getByRole('button', { name: 'Stop', exact: true }).click();
	await expect(rows.nth(0)).toContainText('Stopped');
	expect(mutations()).toHaveLength(2);
	expect(mutations()[1]).toMatchObject({
		query: 'mutation ($id: PrefixedID!) { docker { stop(id: $id) { id } } }',
		variables: { id: PLEX }
	});
	for (const s of seen) expect(s.key).toBe(KEY);
});

test('with login off there are no controls and the route refuses', async ({ page, request }) => {
	resetContainers();
	await seedLive(request);
	seen = [];
	await page.goto('/');
	const view = page.locator('[data-view="status"]').first();
	await expect(view.getByRole('listitem')).toHaveCount(2);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/uDocker/action', {
		data: { target: SONARR, action: 'start' }
	});
	expect(res.status()).toBe(403);
	expect(await res.json()).toEqual({ error: 'login_required' });
	expect(mutations()).toEqual([]);
	expect(containers[SONARR].state).toBe('EXITED');
});

test('guests see no controls and cannot act', async ({ page, request }) => {
	resetContainers();
	await seedLive(request);
	// Login on with guest view, through the API context only: the page stays a guest.
	await loginOn(request, true);
	seen = [];
	await page.goto('/');
	const view = page.locator('[data-view="status"]').first();
	await expect(view.getByRole('listitem')).toHaveCount(2);
	await expect(view.getByRole('button')).toHaveCount(0);

	const res = await page.request.post('/api/cards/uDocker/action', {
		data: { target: SONARR, action: 'start' }
	});
	expect([401, 403]).toContain(res.status());
	expect(mutations()).toEqual([]);
	expect(containers[SONARR].state).toBe('EXITED');
});
