import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Home Assistant integration (M6a). Rendering is checked with an
// intercepted /api/values; the whole flow runs against the real server and a
// local Home Assistant this file starts, never the network. It answers only
// GET requests that carry the bearer token the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A made-up long-lived access token.
const TOKEN = 'eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay1lMmUifQ.bm90LWEtcmVhbC10b2tlbg';
const testdata = path.join(
	import.meta.dirname,
	'../../internal/integration/homeassistant/testdata'
);
const states: Record<string, Buffer> = {
	'sensor.living_room_temperature': readFileSync(path.join(testdata, 'sensor-temperature.json')),
	'binary_sensor.front_door': readFileSync(path.join(testdata, 'binary-door-off.json'))
};
const apiRunning = readFileSync(path.join(testdata, 'api-running.json'));

let ha: http.Server;
let base: string;
let seen: { method: string; path: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	ha = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({ method: req.method ?? '', path: url.pathname, auth: req.headers.authorization });
		if (req.headers.authorization !== `Bearer ${TOKEN}`) {
			res.writeHead(401).end('{"message":"Unauthorized"}');
			return;
		}
		const id = url.pathname.startsWith('/api/states/') ? url.pathname.slice(12) : '';
		const body = url.pathname === '/api/' ? apiRunning : states[id];
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end('{"message":"Entity not found."}');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(body);
	});
	await new Promise<void>((resolve) => ha.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(ha.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => ha.close(() => resolve()));
});

const entityCard = (id: string, extra: Record<string, unknown> = {}) => ({
	id,
	type: 'homeassistant.entities',
	w: 2,
	h: 2,
	options: { connection: 'cHome', entities: ['sensor.living_room_temperature'] },
	...extra
});

/** A board with an entities card, a stat card and one in a list section. */
async function seedCards(request: Parameters<typeof seed>[0]) {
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
						{ id: 'sRows', title: 'Rows', span: 1, layout: 'list', cards: [entityCard('hRow')] },
						{
							id: 'sSmall',
							title: 'Small',
							span: 2,
							cards: [entityCard('h11', { w: 1, h: 1 }), entityCard('h21', { w: 2, h: 1 })]
						}
					]
				}
			]
		})
	);
}

const rows = [
	{
		id: 'sensor.living_room_temperature',
		name: 'Living room temperature',
		status: 'ok',
		kind: 'sensor',
		state: '21.5',
		unit: '°C',
		icon: 'temperature'
	},
	{
		id: 'binary_sensor.front_door',
		name: 'Front door',
		status: 'ok',
		kind: 'binary',
		on: false,
		stateKey: 'closed',
		icon: 'door'
	},
	{
		id: 'light.kitchen',
		name: 'Kitchen',
		status: 'ok',
		kind: 'toggle',
		on: true,
		stateKey: 'on',
		icon: 'light'
	},
	{
		id: 'switch.coffee_maker',
		name: 'Coffee maker',
		status: 'unavailable',
		kind: 'toggle',
		icon: 'switch'
	},
	{ id: 'sensor.gone', name: 'sensor.gone', status: 'not_found', kind: 'sensor', icon: 'generic' },
	{
		id: 'sensor.markup',
		name: '<b>Hall</b> with a much longer name than the card has room for',
		status: 'ok',
		kind: 'sensor',
		state: '<img src=x onerror=alert(1)>',
		icon: 'mdi:lightbulb'
	},
	{
		id: 'lock.back_door',
		name: 'Back door',
		status: 'ok',
		kind: 'sensor',
		stateKey: 'unlocked',
		icon: 'lock'
	}
];

/** Answers /api/values: the stat card has no number to show, the others do. */
async function routeValues(page: Page) {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = (id: string) => ({
			value:
				id === 'hStat'
					? { data: { items: rows.slice(1) } }
					: {
							data: { items: rows },
							stat: { value: '21.5', unit: '°C', label: 'Living room temperature' }
						},
			fetchedAt: '2026-12-07T10:00:00Z',
			stale: false,
			error: null
		});
		await route.fulfill({ json: Object.fromEntries(ids.map((id) => [id, value(id)])) });
	});
}

test('an entities card shows icons, names and values', async ({ page, request }) => {
	await seedCards(request);
	await routeValues(page);
	await page.goto('/');

	const view = page.locator('[data-view="entities"]').first();
	await expect(view.getByRole('heading')).toHaveText('Home Assistant entities');
	const items = view.getByTestId('entity');
	await expect(items).toHaveCount(7);
	await expect(items.nth(0)).toContainText('Living room temperature');
	await expect(items.nth(0)).toContainText('21.5 °C');
	await expect(items.nth(0).locator('svg[data-icon="temperature"]')).toHaveCount(1);
	await expect(items.nth(1)).toContainText('Closed');
	await expect(items.nth(1).locator('svg[data-icon="door"]')).toHaveCount(1);
	await expect(items.nth(2)).toContainText('On');
	// On/off pills only on binary and toggle rows that are available; never controls.
	await expect(view.getByTestId('entity-pill')).toHaveCount(2);
	await expect(items.nth(1).getByTestId('entity-pill')).toHaveAttribute('data-on', 'false');
	await expect(items.nth(2).getByTestId('entity-pill')).toHaveAttribute('data-on', 'true');
	await expect(view.getByRole('button')).toHaveCount(0);
	await expect(view.getByRole('switch')).toHaveCount(0);
	await expect(view.getByRole('checkbox')).toHaveCount(0);
	await expect(items.nth(3)).toContainText('Unavailable');
	await expect(items.nth(3)).toHaveAttribute('data-status', 'unavailable');
	await expect(items.nth(4)).toContainText('Entity not found');
	await expect(items.nth(4)).toContainText('sensor.gone');
	// Markup is text; an unknown icon is the generic one.
	await expect(items.nth(5)).toContainText('<b>Hall</b>');
	await expect(items.nth(5)).toContainText('<img src=x onerror=alert(1)>');
	await expect(view.locator('img, b')).toHaveCount(0);
	await expect(items.nth(5).locator('svg[data-icon="generic"]')).toHaveCount(1);
	// An unlocked lock draws an open padlock, a closed door a closed one.
	await expect(items.nth(6).locator('svg[data-icon="lock"]')).toHaveAttribute('data-open', 'true');
	await expect(items.nth(1).locator('svg[data-icon="door"]')).toHaveAttribute('data-open', 'false');
	// A cut name shows the friendly name and the id as its tooltip.
	await expect(
		items.nth(0).getByTitle('Living room temperature (sensor.living_room_temperature)')
	).toHaveCount(1);
	// The rows scroll in a region keyboards can focus.
	const region = view.getByRole('region', { name: 'List of Home Assistant entities' });
	await expect(region).toHaveAttribute('tabindex', '0');

	// At the default size (2×2) no row is wider than the card.
	const overflow = await view.evaluate((el) =>
		[...el.querySelectorAll('li')].some((li) => li.scrollWidth > li.clientWidth + 1)
	);
	expect(overflow).toBe(false);
	await expect(items.nth(0).getByText('21.5 °C')).toBeInViewport();
	// Names keep room: at least 6 characters wide in every row.
	const narrowest = await view.evaluate((el) =>
		Math.min(...[...el.querySelectorAll<HTMLElement>('.name')].map((n) => n.clientWidth))
	);
	expect(narrowest).toBeGreaterThanOrEqual(40);

	// The stat variant without a number shows the first row; the list
	// section shows the stat.
	const stat = page.locator('[data-view="entities"]').nth(1);
	await expect(stat).toContainText('Closed');
	await expect(stat).toContainText('Front door');
	const row = page.locator('[data-view="entities"]').nth(2);
	await expect(row).toContainText('Living room temperature');
	await expect(row).toContainText('21.5');
	await expect(row.getByTestId('entity')).toHaveCount(0);

	// One-row cards (1×1 and 2×1): the whole value shows inside the card's
	// padding, the name gives way. Checked again with wider text, as fonts
	// differ between systems.
	for (const spacing of ['normal', '0.08em']) {
		// Set through the DOM: the page's CSP refuses injected style tags.
		await page
			.locator('[data-view="entities"]')
			.evaluateAll(
				(cards: HTMLElement[], s) => cards.forEach((c) => (c.style.letterSpacing = s)),
				spacing
			);
		for (const n of [3, 4]) {
			const small = page.locator('[data-view="entities"]').nth(n);
			await expect(small).toContainText('21.5');
			const fits = await small.evaluate((card) => {
				const style = getComputedStyle(card);
				const box = card.getBoundingClientRect();
				const left = box.left + parseFloat(style.paddingLeft);
				const right = box.right - parseFloat(style.paddingRight);
				const figure = card.querySelector('.figure');
				const value = card.querySelector('.value');
				if (!figure || !value) return 'no value';
				const f = figure.getBoundingClientRect();
				if (f.left < left - 0.5 || f.right > right + 0.5)
					return `figure ${f.left}-${f.right} out of ${left}-${right}`;
				if (value.scrollWidth > value.clientWidth) return 'value cut';
				return figure.textContent?.replace(/\s/g, '') ?? '';
			});
			expect(fits, `card ${n}, letter-spacing ${spacing}`).toBe('21.5°C');
			await expect(small.getByTitle('Living room temperature')).toHaveCount(1);
		}
	}
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('numbers and state words follow the language', async ({ page, request }) => {
		await seedCards(request);
		await routeValues(page);
		await page.goto('/');
		const items = page.locator('[data-view="entities"]').first().getByTestId('entity');
		await expect(items.nth(0)).toContainText('21,5 °C');
		await expect(items.nth(1)).toContainText('Cerrado');
		await expect(items.nth(2)).toContainText('Encendido');
		await expect(items.nth(3)).toContainText('No disponible');
		await expect(items.nth(4)).toContainText('Entidad no encontrada');
		await expect(page.locator('[data-view="entities"]').nth(2)).toContainText('21,5');
		// Longer Spanish words still leave every name 6 characters at 2×2.
		const narrowest = await page
			.locator('[data-view="entities"]')
			.first()
			.evaluate((el) =>
				Math.min(...[...el.querySelectorAll<HTMLElement>('.name')].map((n) => n.clientWidth))
			);
		expect(narrowest).toBeGreaterThanOrEqual(40);
		await expect(
			page.getByRole('region', { name: 'Lista de Entidades de Home Assistant' })
		).toHaveCount(1);
	});
});

test('a Home Assistant connection and an entities card against a local Home Assistant', async ({
	page,
	request
}) => {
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
					sections: [{ id: 'sHome', title: 'House', span: 2, cards: [] }]
				}
			]
		})
	);
	const polls: number[] = [];
	page.on('request', (r) => {
		if (new URL(r.url()).pathname === '/api/values') polls.push(Date.now());
	});
	await page.clock.install();
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Home Assistant' });
	await expect(form).toContainText('Use a dedicated Home Assistant user');
	await form.getByLabel('Name', { exact: true }).fill('House');
	await form.getByLabel('Address', { exact: true }).fill(`${base}/`);
	await form.getByLabel('Long-lived access token').fill(TOKEN);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Home Assistant entities' })
		.click();
	const dlg = page.getByRole('dialog', { name: 'New card: Home Assistant entities' });
	await expect(dlg.getByLabel('Home Assistant')).toHaveValue(/.+/);
	await expect(dlg).toContainText('Settings → Entities in Home Assistant');
	const entities = dlg.getByRole('group', { name: 'Entities' });
	await entities.getByRole('button', { name: '+ Add' }).click();
	await entities.getByLabel('Item 1', { exact: true }).fill('sensor.living_room_temperature');
	await entities.getByRole('button', { name: '+ Add' }).click();
	await entities.getByLabel('Item 2', { exact: true }).fill('binary_sensor.front_door');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);

	const secretPut = page.waitForRequest(
		(r) => r.method() === 'PUT' && /\/api\/connections\/[^/]+\/secret$/.test(r.url())
	);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	const put = await secretPut;
	expect(put.postDataJSON()).toEqual({ value: TOKEN });
	expect((await put.response())?.status()).toBe(200);
	await expect(toolbar).toHaveCount(0);

	// The token is stored for the connection, not in the document.
	const text = await (await request.get('/api/config')).text();
	expect(text).not.toContain(TOKEN);
	const saved = JSON.parse(text) as {
		connections: { id: string; integration: string }[];
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	const conn = saved.connections[0];
	expect(conn).toMatchObject({ integration: 'homeassistant' });
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'homeassistant.entities',
		options: {
			connection: conn.id,
			entities: ['sensor.living_room_temperature', 'binary_sensor.front_door']
		}
	});

	const items = page.locator('[data-view="entities"]').getByTestId('entity');
	await expect(items).toHaveCount(2);
	await expect(items.nth(0)).toContainText('Living room temperature');
	await expect(items.nth(0)).toContainText('21.5 °C');
	await expect(items.nth(1)).toContainText('Front door');
	await expect(items.nth(1)).toContainText('Closed');

	// A 15 s card on the board: the values poll runs every 15 s, not 60 s.
	const before = polls.length;
	await page.clock.runFor(16_000);
	await expect.poll(() => polls.length).toBeGreaterThan(before);

	// Every request to Home Assistant was a GET with the injected token.
	expect(seen.map((r) => r.path)).toEqual(
		expect.arrayContaining([
			'/api/',
			'/api/states/sensor.living_room_temperature',
			'/api/states/binary_sensor.front_door'
		])
	);
	for (const r of seen) expect(r).toMatchObject({ method: 'GET', auth: `Bearer ${TOKEN}` });
});
