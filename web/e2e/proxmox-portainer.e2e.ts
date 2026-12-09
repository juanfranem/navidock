import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Proxmox VE and Portainer cards against the real server (M14e1): both
// services are local servers this file starts, never the network. Each
// answers only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const PVE_KEY = 'user@pve!e2e=0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0';
const PT_KEY = 'ptr_e2e0123456789abcdefABCDEF=';
const integrations = path.join(import.meta.dirname, '../../internal/integration');
const fixture = (integration: string, name: string) =>
	readFileSync(path.join(integrations, integration, 'testdata', name));

type Seen = { method: string; path: string; key: string | undefined };
let pve: http.Server;
let portainer: http.Server;
let pveBase: string;
let ptBase: string;
let pveSeen: Seen[] = [];
let ptSeen: Seen[] = [];

function serve(
	seen: () => Seen[],
	header: string,
	want: string,
	routes: Record<string, Buffer>
): http.Server {
	return http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen().push({
			method: req.method ?? '',
			path: url.pathname,
			key: req.headers[header] as string
		});
		if (req.headers[header] !== want) {
			res.writeHead(401).end();
			return;
		}
		const body = routes[url.pathname];
		if (req.method !== 'GET' || body === undefined) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
}

test.beforeAll(async () => {
	pve = serve(() => pveSeen, 'authorization', `PVEAPIToken=${PVE_KEY}`, {
		'/api2/json/version': fixture('proxmox', 'version.json'),
		'/api2/json/nodes': fixture('proxmox', 'nodes.json'),
		'/api2/json/cluster/resources': fixture('proxmox', 'resources-vm.json')
	});
	portainer = serve(() => ptSeen, 'x-api-key', PT_KEY, {
		'/api/endpoints': fixture('portainer', 'endpoints.json'),
		'/api/endpoints/2/docker/containers/json': fixture('portainer', 'containers.json')
	});
	for (const s of [pve, portainer]) {
		await new Promise<void>((resolve) => s.listen(0, '127.0.0.1', resolve));
	}
	pveBase = `http://127.0.0.1:${(pve.address() as AddressInfo).port}`;
	ptBase = `http://127.0.0.1:${(portainer.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	for (const s of [pve, portainer]) {
		await new Promise<void>((resolve) => s.close(() => resolve()));
	}
});

test.beforeEach(async ({ request }) => {
	pveSeen = [];
	ptSeen = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sHome', title: 'Home', span: 2, cards: [] }]
				}
			]
		})
	);
});

/** Add a connection through the UI, test it, then add one card and save. */
async function addCard(
	page: Page,
	o: { service: string; address: string; keyLabel: string; key: string; card: string; env?: string }
) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: o.service });
	await form.getByLabel('Name', { exact: true }).fill('Lab');
	await form.getByLabel('Server address').fill(o.address);
	await form.getByLabel(o.keyLabel).fill(o.key);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: o.card })
		.click();
	const dialog = page.getByRole('dialog', { name: `New card: ${o.card}` });
	if (o.env) await dialog.getByLabel('Environment number').fill(o.env);
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
}

test('Proxmox guests card: rows, states and a token kept out of the config', async ({
	page,
	request
}) => {
	await addCard(page, {
		service: 'Proxmox VE server',
		address: pveBase,
		keyLabel: 'API token',
		key: PVE_KEY,
		card: 'Proxmox: virtual machines and containers'
	});

	const view = page.locator('[data-view="status"]');
	await expect(view.getByRole('heading')).toHaveText('Proxmox: virtual machines and containers');
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(7);
	await expect(rows.nth(0)).toContainText('Dns');
	await expect(rows.nth(0)).toContainText('Running');
	await expect(rows.nth(1)).toContainText('web');
	// A container without a name shows its number; the template is not listed.
	await expect(rows.nth(2)).toContainText('105');
	await expect(rows.nth(2)).toContainText('Stopped');
	await expect(rows.nth(6)).toContainText('paused-vm');
	await expect(rows.nth(6)).toContainText('Paused');
	await expect(view).not.toContainText('ubuntu-template');

	// Stored for real, and the token is not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PVE_KEY);
	expect(text).toContain('"proxmox"');

	// The Test button and the card sent the token, and only read.
	expect(pveSeen.length).toBeGreaterThanOrEqual(2);
	for (const r of pveSeen) {
		expect(r).toMatchObject({ method: 'GET', key: `PVEAPIToken=${PVE_KEY}` });
	}
	expect(pveSeen.some((r) => r.path === '/api2/json/cluster/resources')).toBe(true);
});

test('Portainer containers card: rows, states and links', async ({ page, request }) => {
	await addCard(page, {
		service: 'Portainer server',
		address: ptBase,
		keyLabel: 'Access token',
		key: PT_KEY,
		card: 'Portainer: containers',
		env: '2'
	});

	const view = page.locator('[data-view="status"]');
	await expect(view.getByRole('heading')).toHaveText('Portainer: containers');
	const rows = view.getByRole('listitem');
	await expect(rows).toHaveCount(6);
	await expect(rows.nth(0)).toContainText('authelia');
	await expect(rows.nth(0)).toContainText('Running');
	await expect(rows.nth(0).getByRole('link', { name: 'authelia' })).toHaveAttribute(
		'href',
		`${ptBase}/#!/2/docker/containers/${'1'.repeat(64)}`
	);
	await expect(rows.nth(2)).toContainText('cadvisor');
	await expect(rows.nth(2)).toContainText('Paused');
	await expect(rows.nth(4)).toContainText('gitea');
	await expect(rows.nth(4)).toContainText('Stopped');

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(PT_KEY);

	expect(ptSeen.length).toBeGreaterThanOrEqual(2);
	for (const r of ptSeen) {
		expect(r).toMatchObject({ method: 'GET', key: PT_KEY });
	}
	expect(ptSeen.some((r) => r.path === '/api/endpoints/2/docker/containers/json')).toBe(true);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('states follow the language', async ({ page, request }) => {
		const card = (id: string, type: string, connection: string, extra = {}) => ({
			id,
			type,
			w: 2,
			h: 3,
			options: { connection, ...extra }
		});
		await seed(
			request,
			JSON.stringify({
				version: SCHEMA_VERSION,
				connections: [
					{ id: 'cPve', integration: 'proxmox', name: 'PVE', options: { url: pveBase } },
					{ id: 'cPt', integration: 'portainer', name: 'Portainer', options: { url: ptBase } }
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
									card('pNodes', 'proxmox.nodes', 'cPve'),
									card('pEnvs', 'portainer.environments', 'cPt'),
									card('pCont', 'portainer.containers', 'cPt', { environment: 2 })
								]
							}
						]
					}
				]
			})
		);
		for (const [id, value] of [
			['cPve', PVE_KEY],
			['cPt', PT_KEY]
		]) {
			const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
			expect(put.ok()).toBe(true);
		}

		await page.goto('/');
		const views = page.locator('[data-view="status"]');
		await expect(views).toHaveCount(3);
		const nodes = views.nth(0).getByRole('listitem');
		await expect(nodes).toHaveCount(3);
		await expect(nodes.nth(0)).toContainText('pve1');
		await expect(nodes.nth(0)).toContainText('Correcto');
		await expect(nodes.nth(1)).toContainText('pve2');
		await expect(nodes.nth(1)).toContainText('Error');
		const containers = views.nth(2).getByRole('listitem');
		await expect(containers.nth(0)).toContainText('En marcha');
		await expect(containers.nth(4)).toContainText('Detenido');
	});
});
