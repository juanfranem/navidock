import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// Synology DSM and OpenMediaVault (M19d2) against local servers this file
// starts, never the network. Both sign in with a user name and password the
// host keeps: the password must only ever be in a login body.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const PASSWORD = 'e2e-fictional-nas-password';
const fixture = (dir: string, name: string) =>
	readFileSync(path.join(import.meta.dirname, `../../internal/integration/${dir}/testdata`, name));

interface Seen {
	method: string;
	url: string;
	body: string;
}
let servers: http.Server[] = [];
let dsm = '';
let omv = '';
let seen: Seen[] = [];

const listen = async (
	handler: (req: http.IncomingMessage, res: http.ServerResponse) => Promise<void>
) => {
	const server = http.createServer((req, res) => void handler(req, res));
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	servers.push(server);
	return `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
};

const bodyOf = (req: http.IncomingMessage) =>
	new Promise<string>((resolve) => {
		let text = '';
		req.on('data', (c: Buffer) => (text += c.toString()));
		req.on('end', () => resolve(text));
	});

test.beforeAll(async () => {
	dsm = await listen(async (req, res) => {
		const body = await bodyOf(req);
		seen.push({ method: req.method ?? '', url: req.url ?? '', body });
		const url = new URL(req.url ?? '/', 'http://localhost');
		const json = { 'Content-Type': 'application/json' };
		if (url.pathname !== '/webapi/entry.cgi') return void res.writeHead(404).end();
		if (req.method === 'POST') {
			const form = new URLSearchParams(body);
			if (form.get('method') === 'login' && form.get('passwd') === PASSWORD) {
				res.writeHead(200, { ...json, 'Set-Cookie': 'id=e2e-dsm-sid; Path=/' });
				res.end('{"success":true,"data":{"sid":"e2e-dsm-sid","synotoken":"e2e-dsm-token"}}');
			} else if (form.get('method') === 'logout') {
				res.writeHead(200, json).end('{"success":true}');
			} else {
				res.writeHead(200, json).end('{"success":false,"error":{"code":400}}');
			}
			return;
		}
		if (
			req.headers['cookie'] !== 'id=e2e-dsm-sid' ||
			req.headers['x-syno-token'] !== 'e2e-dsm-token'
		) {
			res.writeHead(200, json).end('{"success":false,"error":{"code":119}}');
			return;
		}
		const api = url.searchParams.get('api');
		const file =
			api === 'SYNO.Core.System.Utilization'
				? 'utilization.json'
				: api === 'SYNO.Storage.CGI.Storage'
					? 'storage.json'
					: '';
		if (!file) return void res.writeHead(200, json).end('{"success":false,"error":{"code":102}}');
		res.writeHead(200, json).end(fixture('synology', file));
	});
	omv = await listen(async (req, res) => {
		const body = await bodyOf(req);
		seen.push({ method: req.method ?? '', url: req.url ?? '', body });
		const json = { 'Content-Type': 'application/json' };
		if (req.url !== '/rpc.php' || req.method !== 'POST') return void res.writeHead(404).end();
		const call = JSON.parse(body) as {
			service: string;
			method: string;
			params?: { password?: string };
		};
		const key = `${call.service}.${call.method}`;
		if (key === 'session.login') {
			if (call.params?.password !== PASSWORD) {
				res.writeHead(200, json).end('{"response":{"authenticated":false},"error":null}');
				return;
			}
			res.writeHead(200, {
				...json,
				'Set-Cookie': 'X-OPENMEDIAVAULT-SESSIONID=e2e-omv-sid; Path=/'
			});
			res.end('{"response":{"authenticated":true},"error":null}');
			return;
		}
		if (key === 'session.logout')
			return void res.writeHead(200, json).end('{"response":null,"error":null}');
		if (req.headers['cookie'] !== 'X-OPENMEDIAVAULT-SESSIONID=e2e-omv-sid') {
			res.writeHead(401).end();
			return;
		}
		if (key === 'system.getInformation')
			res.writeHead(200, json).end(fixture('openmediavault', 'information.json'));
		else if (key === 'filesystemmgmt.enumerateMountedFilesystems')
			res.writeHead(200, json).end(fixture('openmediavault', 'filesystems.json'));
		else res.writeHead(200, json).end('{"response":null,"error":{"code":1,"message":"x"}}');
	});
});

test.afterAll(async () => {
	await Promise.all(servers.map((s) => new Promise<void>((resolve) => s.close(() => resolve()))));
	servers = [];
});

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sSrv', title: 'Servers', span: 3, cards: [] }]
				}
			]
		})
	);
});

async function connect(page: import('@playwright/test').Page, service: string, address: string) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: service });
	await form.getByLabel('Name', { exact: true }).fill('NAS');
	await form.getByLabel('Server address').fill(address);
	await form.getByLabel('User name').fill('navidock');
	await form.getByLabel('Password').fill(PASSWORD);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	return toolbar;
}

async function addCard(page: import('@playwright/test').Page, kind: string) {
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: kind })
		.click();
	const dialog = page.getByRole('dialog', { name: `New card: ${kind}` });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
}

async function save(
	page: import('@playwright/test').Page,
	request: import('@playwright/test').APIRequestContext,
	integration: string
) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PASSWORD);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration }] });
}

function noPasswordOutsideLogin() {
	expect(seen.length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r.url).not.toContain(PASSWORD);
		if (!/login/.test(r.body)) expect(r.body).not.toContain(PASSWORD);
	}
}

test('a Synology DSM connection and its cards', async ({ page, request }) => {
	await connect(page, 'Synology DiskStation', dsm);
	await addCard(page, 'Synology: system');
	await addCard(page, 'Synology: volumes');
	await save(page, request, 'synology');
	await expect(page.getByRole('meter', { name: 'CPU' })).toHaveAttribute('aria-valuenow', '18');
	await expect(page.getByRole('meter', { name: 'Memory' })).toHaveAttribute('aria-valuenow', '41');
	await expect(page.getByText('Volume 1')).toBeVisible();
	noPasswordOutsideLogin();
});

test('an OpenMediaVault connection and its cards', async ({ page, request }) => {
	await connect(page, 'OpenMediaVault server', omv);
	await addCard(page, 'OpenMediaVault: system');
	await addCard(page, 'OpenMediaVault: file systems');
	await save(page, request, 'openmediavault');
	await expect(page.getByRole('meter', { name: 'CPU' })).toHaveAttribute('aria-valuenow', '18');
	await expect(page.getByRole('meter', { name: 'Memory' })).toHaveAttribute('aria-valuenow', '40');
	await expect(page.getByText('/dev/sdb1')).toBeVisible();
	noPasswordOutsideLogin();
});
