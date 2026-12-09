import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Home Assistant history card and the thermostat and cover rows of the
// entities card (M13a2, ADR 0059, ADR 0068) against the real server and a
// local Home Assistant this file starts, never the network. It answers only
// GET requests that carry the bearer token the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// A made-up long-lived access token.
const TOKEN = 'eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay1lMmUifQ.bm90LWEtcmVhbC10b2tlbg';

let ha: http.Server;
let base: string;
let seen: { method: string; path: string; query: URLSearchParams; auth: string | undefined }[] = [];

const hoursAgo = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString();
const state = (entity_id: string, value: string, last_changed: string) => ({
	entity_id,
	state: value,
	attributes: { unit_of_measurement: '°C', friendly_name: 'Living room temperature' },
	last_changed
});

test.beforeAll(async () => {
	ha = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			query: url.searchParams,
			auth: req.headers.authorization
		});
		const json = (body: unknown) => {
			res.writeHead(200, { 'Content-Type': 'application/json' });
			res.end(JSON.stringify(body));
		};
		if (req.headers.authorization !== `Bearer ${TOKEN}`) {
			res.writeHead(401).end('{"message":"Unauthorized"}');
		} else if (req.method !== 'GET') {
			res.writeHead(405).end('{}');
		} else if (url.pathname === '/api/') {
			json({ message: 'API running.' });
		} else if (url.pathname === '/api/config') {
			json({ unit_system: { temperature: '°C' } });
		} else if (url.pathname === '/api/states/climate.living_room') {
			json({
				entity_id: 'climate.living_room',
				state: 'heat',
				attributes: {
					current_temperature: 21.5,
					temperature: 22,
					hvac_action: 'heating',
					friendly_name: 'Living room thermostat'
				},
				last_changed: hoursAgo(3)
			});
		} else if (url.pathname === '/api/states/cover.living_blind') {
			json({
				entity_id: 'cover.living_blind',
				state: 'open',
				attributes: { current_position: 40, friendly_name: 'Living room blind' },
				last_changed: hoursAgo(5)
			});
		} else if (url.pathname.startsWith('/api/history/period/')) {
			const id = 'sensor.living_room_temperature';
			json([
				[
					state(id, '19.5', hoursAgo(30)),
					{ state: '20', last_changed: hoursAgo(20) },
					{ state: '21', last_changed: hoursAgo(12) },
					{ state: 'unavailable', last_changed: hoursAgo(8) },
					{ state: '21.5', last_changed: hoursAgo(6) },
					state(id, '22', hoursAgo(1))
				]
			]);
		} else {
			res.writeHead(404).end('{"message":"Entity not found."}');
		}
	});
	await new Promise<void>((resolve) => ha.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(ha.address() as AddressInfo).port}`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => ha.close(() => resolve()));
});

async function seedCards(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cHome', integration: 'homeassistant', name: 'House', options: { url: base } }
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
								{
									id: 'hHist',
									type: 'homeassistant.history',
									w: 2,
									h: 2,
									options: {
										connection: 'cHome',
										entities: ['sensor.living_room_temperature'],
										hours: 24
									}
								},
								{
									id: 'hEnt',
									type: 'homeassistant.entities',
									w: 2,
									h: 2,
									options: {
										connection: 'cHome',
										entities: ['climate.living_room', 'cover.living_blind']
									}
								}
							]
						}
					]
				}
			]
		})
	);
	const res = await request.put('/api/connections/cHome/secret', { data: { value: TOKEN } });
	if (!res.ok()) throw new Error(`saving the token failed: ${res.status()} ${await res.text()}`);
}

test('a history card draws the sensor line and a thermostat row shows target and activity', async ({
	page,
	request
}) => {
	seen = [];
	await seedCards(request);
	await page.goto('/');

	const chart = page.locator('[data-view="chart"]');
	await expect(chart.getByRole('heading')).toHaveText('Home Assistant history');
	const series = chart.getByTestId('chart-series');
	await expect(series).toHaveCount(1);
	await expect(series).toContainText('Living room temperature');
	await expect(chart.getByTestId('chart-last')).toHaveText(/^22\s°C$/);
	// One line, broken at the hole.
	await expect(chart.getByTestId('chart-line')).toHaveCount(1);
	await expect(chart.getByTestId('chart-line').locator('path')).toHaveCount(2);

	const rows = page.locator('[data-view="entities"]').getByTestId('entity');
	await expect(rows).toHaveCount(2);
	const climate = rows.nth(0);
	await expect(climate.locator('svg[data-icon="thermostat"]')).toHaveCount(1);
	await expect(climate).toContainText('Living room thermostat');
	await expect(climate).toContainText('21.5 °C');
	await expect(climate).toContainText('→');
	await expect(climate).toContainText('target 22 °C');
	await expect(climate.getByTestId('entity-activity')).toHaveText('Heating');
	const blind = rows.nth(1);
	await expect(blind).toContainText('Open');
	await expect(blind).toContainText('· 40%');
	await expect(blind.getByRole('button')).toHaveCount(0);

	// Every request to Home Assistant was a GET with the injected token, and
	// the history was asked once, in the documented form.
	for (const r of seen) {
		expect(r.method).toBe('GET');
		expect(r.auth).toBe(`Bearer ${TOKEN}`);
	}
	const history = seen.filter((r) => r.path.startsWith('/api/history/period/'));
	expect(history).toHaveLength(1);
	expect(history[0].query.get('filter_entity_id')).toBe('sensor.living_room_temperature');
	expect(history[0].query.has('minimal_response')).toBe(true);
	expect(history[0].query.has('no_attributes')).toBe(false);
	expect(history[0].query.get('end_time')).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+00:00$/);
	// /api/config once for the climate row.
	expect(seen.filter((r) => r.path === '/api/config')).toHaveLength(1);
	// The page never learns the address nor the token of Home Assistant.
	expect(await page.content()).not.toContain(TOKEN);
	expect(await page.content()).not.toContain(base);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the target, the activity and the position follow the language', async ({
		page,
		request
	}) => {
		await seedCards(request);
		await page.goto('/');
		const rows = page.locator('[data-view="entities"]').getByTestId('entity');
		await expect(rows.nth(0)).toContainText('21,5 °C');
		await expect(rows.nth(0)).toContainText('objetivo 22 °C');
		await expect(rows.nth(0).getByTestId('entity-activity')).toHaveText('Calentando');
		await expect(rows.nth(1)).toContainText('Abierto');
		await expect(rows.nth(1)).toContainText(/·\s*40\s*%/);
		await expect(page.locator('[data-view="chart"]').getByTestId('chart-last')).toHaveText(
			/^22\s°C$/
		);
	});
});
