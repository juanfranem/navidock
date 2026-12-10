import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import https from 'node:https';
import type { AddressInfo } from 'node:net';
import type { Duplex } from 'node:stream';
import os from 'node:os';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The TrueNAS cards against the real server (M19d1): TrueNAS is a local wss
// server this file starts (a hand-written WebSocket, no dependency), never the
// network. The API key must arrive in the sign-in message and nowhere else.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

const USER_NAME = 'navidock';
const API_KEY = 'e2e-fictional-truenas-api-key-0123456789';
const fixture = (name: string): unknown =>
	JSON.parse(
		readFileSync(
			path.join(import.meta.dirname, '../../internal/integration/truenas/testdata', name),
			'utf8'
		)
	);
const results: Record<string, unknown> = {
	'system.info': fixture('system-info.json'),
	'pool.query': fixture('pool-query.json'),
	'disk.temperatures': fixture('disk-temperatures.json'),
	'alert.list': fixture('alert-list.json')
};

let server: https.Server;
let base: string;
let dir: string;
let methods: string[] = [];
let badKeys = 0;

/** One unfragmented text frame, from the server (unmasked). */
function frame(text: string): Buffer {
	const body = Buffer.from(text);
	const head =
		body.length < 126
			? Buffer.from([0x81, body.length])
			: Buffer.from([0x81, 126, body.length >> 8, body.length & 255]);
	return Buffer.concat([head, body]);
}

/** The text of one masked client frame (small, unfragmented), or null for any other. */
function unframe(buf: Buffer): string | null {
	if (buf.length < 6 || (buf[0] & 0x0f) !== 1) return null;
	let len = buf[1] & 0x7f;
	let off = 2;
	if (len === 126) {
		len = buf.readUInt16BE(2);
		off = 4;
	}
	const mask = buf.subarray(off, off + 4);
	const data = Buffer.from(buf.subarray(off + 4, off + 4 + len));
	for (let i = 0; i < data.length; i++) data[i] ^= mask[i % 4];
	return data.toString('utf8');
}

function onMessage(socket: Duplex, text: string) {
	const req = JSON.parse(text) as { id: number; method: string; params: unknown[] };
	const reply = (body: object) =>
		socket.write(frame(JSON.stringify({ jsonrpc: '2.0', id: req.id, ...body })));
	if (req.method === 'auth.login_ex') {
		const p = req.params[0] as { username?: string; api_key?: string };
		const ok = p.username === USER_NAME && p.api_key === API_KEY;
		if (!ok) badKeys++;
		reply({ result: { response_type: ok ? 'SUCCESS' : 'AUTH_ERR' } });
		return;
	}
	methods.push(req.method);
	if (req.method in results) reply({ result: results[req.method] });
	else reply({ error: { code: -32601, data: { errname: 'ENOMETHOD' } } });
}

test.beforeAll(async () => {
	dir = mkdtempSync(path.join(os.tmpdir(), 'navidock-truenas-'));
	execFileSync(
		'openssl',
		[
			'req',
			'-x509',
			'-newkey',
			'rsa:2048',
			'-nodes',
			'-days',
			'2',
			'-subj',
			'/CN=127.0.0.1'
		].concat(['-keyout', path.join(dir, 'key.pem'), '-out', path.join(dir, 'cert.pem')]),
		{ stdio: 'ignore' }
	);
	server = https.createServer({
		key: readFileSync(path.join(dir, 'key.pem')),
		cert: readFileSync(path.join(dir, 'cert.pem'))
	});
	server.on('upgrade', (req, socket) => {
		const key = req.headers['sec-websocket-key'];
		if (req.url !== '/api/current' || typeof key !== 'string') {
			socket.destroy();
			return;
		}
		const accept = createHash('sha1')
			.update(key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11')
			.digest('base64');
		socket.write(
			'HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n' +
				`Sec-WebSocket-Accept: ${accept}\r\n\r\n`
		);
		socket.on('data', (buf: Buffer) => {
			if ((buf[0] & 0x0f) === 8) {
				socket.end(Buffer.from([0x88, 0]));
				return;
			}
			const text = unframe(buf);
			if (text !== null) onMessage(socket, text);
		});
		socket.on('error', () => undefined);
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	base = `https://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => server.close(() => resolve()));
	rmSync(dir, { recursive: true, force: true });
});

test.beforeEach(async ({ request }) => {
	methods = [];
	badKeys = 0;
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

test('a TrueNAS connection with pools and disks cards', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'TrueNAS server' });
	await form.getByLabel('Name', { exact: true }).fill('NAS');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('User name').fill(USER_NAME);
	await form.getByLabel('API key').fill(API_KEY);
	await form.getByLabel('Skip TLS certificate verification').check();
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('NAS');
	await list.getByRole('button', { name: 'Close' }).click();

	for (const name of ['TrueNAS: pools', 'TrueNAS: disks']) {
		await page.getByRole('button', { name: '+ Add card' }).click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name })
			.click();
		const dialog = page.getByRole('dialog', { name: `New card: ${name}` });
		await dialog.getByRole('button', { name: 'Apply' }).click();
		await expect(dialog).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(API_KEY);
	expect(JSON.parse(text) as unknown).toMatchObject({ connections: [{ integration: 'truenas' }] });

	const cards = page.locator('[data-view="status"]');
	await expect(cards.first()).toContainText('tank');
	await expect(cards.first()).toContainText('scratch');
	await expect(cards.nth(1)).toContainText('sda');
	await expect(cards.nth(1)).toContainText('41');

	expect(methods).toContain('pool.query');
	expect(methods).toContain('disk.temperatures');
	expect(badKeys).toBe(0);
});
