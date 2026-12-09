import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { allowAllActions, expect, seed, SCHEMA_VERSION, test } from './helpers';

// Starting, stopping and restarting containers through Portainer (M17e,
// ADR 0073), against the real server and a local fake Portainer this file
// starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const USER = 'admin';
const PASSWORD = 'password1';
const KEY = '0123456789abcdef0123456789abcdef';
const WEB = 'a'.repeat(64);
const OLD = 'b'.repeat(64);
const FROZEN = 'c'.repeat(64);

let portainer: http.Server;
let base: string;
/** Every write the fake received: method, path and token header. */
let writes: { method: string; path: string; key: string | undefined }[] = [];

test.beforeAll(async () => {
	portainer = http.createServer((req, res) => {
		const url = req.url ?? '';
		if (
			req.method === 'POST' &&
			/^\/api\/endpoints\/2\/docker\/containers\/[0-9a-f]+\/\w+$/.test(url)
		) {
			writes.push({ method: req.method, path: url, key: req.headers['x-api-key'] as string });
			res.writeHead(204);
			res.end();
			return;
		}
		if (url.startsWith('/api/endpoints/2/docker/containers/json')) {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(
				JSON.stringify([
					{ Id: WEB, Names: ['/web'], State: 'running', Status: 'Up 2 hours' },
					{ Id: OLD, Names: ['/old'], State: 'exited', Status: 'Exited (0) 3 days ago' },
					{ Id: FROZEN, Names: ['/frozen'], State: 'paused', Status: 'Up (Paused)' }
				])
			);
			return;
		}
		res.writeHead(404);
		res.end('{}');
	});
	await new Promise<void>((resolve) => portainer.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(portainer.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => portainer.close(() => resolve()));
});

async function setLogin(request: APIRequestContext, enabled: boolean) {
	const body = enabled
		? { enabled, guestView: false, admin: { username: USER, password: PASSWORD } }
		: { enabled, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', {
			data: enabled ? { enabled, guestView: false } : body
		});
	}
	if (!res.ok()) throw new Error(`setting login failed: ${res.status()}`);
	if (enabled && wantActions) await allowAllActions(request);
}

test.afterEach(async ({ request }) => {
	await setLogin(request, false);
});

// Turning login on switches every "Allow actions" off (#165): setLogin puts them back.
let wantActions = false;

async function seedBoard(request: APIRequestContext, allowActions: boolean) {
	wantActions = allowActions;
	writes = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{
					id: 'cPort',
					integration: 'portainer',
					name: 'Portainer',
					...(allowActions ? { allowActions: true } : {}),
					options: { url: base }
				}
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sCtr',
							title: 'Containers',
							span: 2,
							cards: [
								{
									id: 'rCtr',
									type: 'portainer.containers',
									w: 2,
									h: 3,
									options: { connection: 'cPort', environment: 2, show: 'all' }
								}
							]
						}
					]
				}
			]
		})
	);
	const put = await request.put('/api/connections/cPort/secret', { data: { value: KEY } });
	expect(put.ok()).toBe(true);
}

async function signIn(page: import('@playwright/test').Page) {
	await setLogin(page.request, true);
	const login = await page.request.post('/api/auth/login', {
		data: { username: USER, password: PASSWORD }
	});
	expect(login.ok()).toBe(true);
}

test('buttons follow the state, stop asks first, start acts at once', async ({ page, request }) => {
	await seedBoard(request, true);
	await signIn(page);
	await page.goto('/');

	// running: stop and restart; stopped: start; paused: nothing.
	await expect(page.getByRole('button', { name: 'Stop web' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Restart web' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Start old' })).toBeVisible();
	await expect(page.getByRole('button', { name: /frozen/ })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Start web', exact: true })).toHaveCount(0);

	// Cancelling the confirmation sends nothing.
	await page.getByRole('button', { name: 'Stop web' }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog).toContainText('Stop web?');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toHaveCount(0);
	expect(writes).toEqual([]);

	// Confirming sends exactly one stop.
	await page.getByRole('button', { name: 'Stop web' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Stop', exact: true }).click();
	await expect.poll(() => writes.length).toBe(1);
	expect(writes[0]).toEqual({
		method: 'POST',
		path: `/api/endpoints/2/docker/containers/${WEB}/stop`,
		key: KEY
	});

	// Start needs no confirmation.
	const start = page.getByRole('button', { name: 'Start old' });
	await expect(start).toHaveAttribute('aria-disabled', 'false', { timeout: 3000 });
	await start.click();
	await expect.poll(() => writes.length).toBe(2);
	expect(writes[1].path).toBe(`/api/endpoints/2/docker/containers/${OLD}/start`);
	await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('with the connection switch off there are no controls and nothing is sent', async ({
	page,
	request
}) => {
	await seedBoard(request, false);
	await signIn(page);
	await page.goto('/');
	await expect(page.getByText('web', { exact: true })).toBeVisible();
	await expect(page.getByRole('button', { name: /^(Start|Stop|Restart) / })).toHaveCount(0);

	const res = await page.request.post('/api/cards/rCtr/action', {
		data: { target: WEB, action: 'stop' }
	});
	expect(res.status()).toBe(403);
	expect(await res.json()).toEqual({ error: 'actions_disabled' });
	expect(writes).toEqual([]);
});
