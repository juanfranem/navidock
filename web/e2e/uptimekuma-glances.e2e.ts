import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Locator, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Uptime Kuma and Glances integrations (M14e2) against local fake
// servers, never the network. Uptime Kuma serves a public status page; the
// Glances fake wants HTTP Basic, as Glances started with --password.

const PASSWORD = 'correct-horse-battery';
const BASIC = 'Basic ' + Buffer.from(`glances:${PASSWORD}`).toString('base64');
const dir = path.join(import.meta.dirname, '../../internal/integration');
const read = (file: string) => readFileSync(path.join(dir, file));
const page_ = read('uptimekuma/testdata/page.json');
const beats = read('uptimekuma/testdata/heartbeat.json');
const plugins: Record<string, Buffer> = {
	cpu: read('glances/testdata/cpu.json'),
	mem: read('glances/testdata/mem.json'),
	memswap: read('glances/testdata/memswap.json'),
	load: read('glances/testdata/load.json'),
	fs: read('glances/testdata/fs.json')
};

let uk: http.Server;
let gl: http.Server;
let ukBase: string;
let glBase: string;
let ukSeen: { method: string; path: string; auth: string | undefined }[] = [];
let glSeen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	uk = http.createServer((req, res) => {
		ukSeen.push({ method: req.method ?? '', path: req.url ?? '', auth: req.headers.authorization });
		const send = (body: Buffer) => {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(body);
		};
		if (req.url === '/api/status-page/homelab') send(page_);
		else if (req.url === '/api/status-page/heartbeat/homelab') send(beats);
		else res.writeHead(404).end();
	});
	gl = http.createServer((req, res) => {
		glSeen.push({ method: req.method ?? '', path: req.url ?? '', auth: req.headers.authorization });
		if (req.headers.authorization !== BASIC) {
			res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="Glances"' }).end();
			return;
		}
		const name = /^\/api\/5\/(\w+)$/.exec(req.url ?? '')?.[1];
		if (req.method !== 'GET' || !name || !plugins[name]) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(plugins[name]);
	});
	await new Promise<void>((resolve) => uk.listen(0, '127.0.0.1', resolve));
	await new Promise<void>((resolve) => gl.listen(0, '127.0.0.1', resolve));
	ukBase = `http://127.0.0.1:${(uk.address() as AddressInfo).port}`;
	glBase = `http://127.0.0.1:${(gl.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => uk.close(() => resolve()));
	await new Promise<void>((resolve) => gl.close(() => resolve()));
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
				sections: [{ id: 'sSrv', title: 'Server', span: 3, cards }]
			}
		]
	});
}

test.beforeEach(async ({ request }) => {
	ukSeen = [];
	glSeen = [];
	await seed(request, board());
});

async function openConnections(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	return { toolbar, list: page.getByRole('dialog', { name: 'Connections' }) };
}

async function addConnection(
	page: Page,
	list: Locator,
	service: string,
	address: string,
	fill: (form: Locator) => Promise<void>
) {
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: service });
	await form.getByLabel('Name', { exact: true }).fill(service);
	await form.getByLabel('Server address').fill(address);
	await fill(form);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection').filter({ hasText: service })).toHaveCount(1);
}

async function addCard(page: Page, card: string) {
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: card })
		.click();
	const dialog = page.getByRole('dialog', { name: `New card: ${card}` });
	await dialog.getByRole('button', { name: 'Apply' }).click();
	await expect(dialog).toHaveCount(0);
}

test.describe('added through the UI', () => {
	test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

	test('Uptime Kuma and Glances connections and their cards', async ({ page, request }) => {
		const { toolbar, list } = await openConnections(page);
		await addConnection(page, list, 'Uptime Kuma status page', ukBase, async (form) => {
			await form.getByLabel('Status page slug').fill('homelab');
		});
		// The test read the status page, with no credential.
		expect(ukSeen.map((r) => r.path)).toEqual(['/api/status-page/homelab']);

		await addConnection(page, list, 'Glances server', glBase, async (form) => {
			await expect(form.getByLabel('User name')).toHaveValue('glances');
			await form.getByLabel('Password').fill(PASSWORD);
			await expect(form).toContainText('The password will be sent unencrypted');
		});
		expect(glSeen.map((r) => r.path)).toEqual(['/api/5/cpu']);
		await list.getByRole('button', { name: 'Close' }).click();

		await addCard(page, 'Uptime Kuma: monitors');
		await addCard(page, 'Glances: system');
		await addCard(page, 'Glances: disks');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(toolbar).toHaveCount(0);

		// Stored for real, and the password is not in the document.
		const text = await (await request.get('/api/config')).text();
		expect(text).not.toContain(PASSWORD);
		expect(JSON.parse(text) as unknown).toMatchObject({
			connections: [{ integration: 'uptimekuma' }, { integration: 'glances' }]
		});

		const monitors = page.locator('[data-view="status"]').filter({ hasText: 'Home Lab' });
		await expect(monitors.getByRole('heading')).toHaveText('Home Lab');
		const rows = monitors.getByRole('listitem');
		await expect(rows).toHaveCount(6);
		await expect(rows.nth(0)).toContainText('Router');
		await expect(rows.nth(0)).toContainText('OK');
		await expect(rows.nth(1)).toContainText('NAS');
		await expect(rows.nth(1)).toContainText('Error');
		await expect(rows.nth(2)).toContainText('Warning');
		await expect(rows.nth(3)).toContainText('Paused');
		await expect(rows.nth(5)).toContainText('Unknown');

		const gauges = page.locator('[data-view="gauge"]');
		await expect(gauges.getByRole('meter', { name: 'CPU' })).toHaveAttribute('aria-valuenow', '12');
		await expect(gauges.getByRole('meter', { name: 'Memory' })).toHaveAttribute(
			'aria-valuenow',
			'46'
		);
		await expect(gauges.getByRole('meter', { name: 'Swap' })).toHaveAttribute(
			'aria-valuenow',
			'25'
		);
		await expect(gauges.getByRole('meter', { name: 'Load' })).toHaveAttribute(
			'aria-valuenow',
			'31'
		);

		const disks = page.locator('[data-view="status"]').filter({ hasText: '/mnt/media' });
		await expect(disks.getByRole('listitem')).toHaveCount(4);
		await expect(disks.getByRole('listitem').nth(2)).toContainText('/mnt/data');
		await expect(disks.getByRole('listitem').nth(2)).toContainText('Error');

		// Uptime Kuma got two public GETs and no credential; Glances only GETs,
		// every one with the Basic header the host built.
		expect(ukSeen.some((r) => r.path === '/api/status-page/heartbeat/homelab')).toBe(true);
		for (const r of ukSeen) expect(r).toMatchObject({ method: 'GET', auth: undefined });
		expect(glSeen.length).toBeGreaterThan(5);
		for (const r of glSeen) {
			expect(r.method).toBe('GET');
			expect(r.auth).toBe(BASIC);
			expect(r.path).toMatch(/^\/api\/5\/(cpu|mem|memswap|load|fs)$/);
		}
	});
});

const texts = {
	'en-US': {
		ok: 'OK',
		error: 'Error',
		warning: 'Warning',
		paused: 'Paused',
		unknown: 'Unknown',
		cpu: 'CPU',
		memory: 'Memory',
		swap: 'Swap',
		load: 'Load'
	},
	'es-ES': {
		ok: 'Correcto',
		error: 'Error',
		warning: 'Aviso',
		paused: 'En pausa',
		unknown: 'Desconocido',
		cpu: 'CPU',
		memory: 'Memoria',
		swap: 'Swap',
		load: 'Carga'
	}
} as const;

for (const [locale, t] of Object.entries(texts)) {
	test.describe(`cards in ${locale}`, () => {
		test.use({ locale, viewport: { width: 1440, height: 1100 } });

		test('rows and gauges are translated', async ({ page, request }) => {
			await seed(
				request,
				board(
					[
						{ id: 'cMon', type: 'uptimekuma.monitors', w: 4, h: 3, options: { connection: 'cUk' } },
						{ id: 'cSys', type: 'glances.system', w: 4, h: 2, options: { connection: 'cGl' } },
						{ id: 'cDisk', type: 'glances.disks', w: 4, h: 2, options: { connection: 'cGl' } }
					],
					[
						{
							id: 'cUk',
							integration: 'uptimekuma',
							name: 'Uptime Kuma',
							options: { url: ukBase, slug: 'homelab' }
						},
						{
							id: 'cGl',
							integration: 'glances',
							name: 'Glances',
							options: { url: glBase, apiVersion: '5', username: 'glances' }
						}
					]
				)
			);
			const put = await request.put('/api/connections/cGl/secret', { data: { value: PASSWORD } });
			expect(put.ok()).toBe(true);

			await page.goto('/');
			const monitors = page.locator('[data-view="status"]').filter({ hasText: 'Home Lab' });
			const rows = monitors.getByRole('listitem');
			await expect(rows).toHaveCount(6);
			await expect(rows.nth(0)).toContainText(t.ok);
			await expect(rows.nth(1)).toContainText(t.error);
			await expect(rows.nth(2)).toContainText(t.warning);
			await expect(rows.nth(3)).toContainText(t.paused);
			await expect(rows.nth(5)).toContainText(t.unknown);

			const gauges = page.locator('[data-view="gauge"]');
			await expect(gauges.getByRole('meter', { name: t.cpu })).toHaveAttribute(
				'aria-valuenow',
				'12'
			);
			await expect(gauges.getByRole('meter', { name: t.memory })).toHaveAttribute(
				'aria-valuenow',
				'46'
			);
			await expect(gauges.getByRole('meter', { name: t.swap })).toHaveAttribute(
				'aria-valuenow',
				'25'
			);
			await expect(gauges.getByRole('meter', { name: t.load })).toHaveAttribute(
				'aria-valuenow',
				'31'
			);
			await expect(
				page.locator('[data-view="status"]').filter({ hasText: '/mnt/media' })
			).toBeVisible();
			for (const r of glSeen) expect(r.auth).toBe(BASIC);
			expect(glSeen.length).toBeGreaterThan(0);
		});
	});
}
