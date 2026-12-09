import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The merged Agenda card (M18c) against local fake iCal, Sonarr and Home
// Assistant servers, never the network.

test.use({ locale: 'en-US', timezoneId: 'UTC', viewport: { width: 1440, height: 900 } });

const ICAL_PATH = '/cal/private-E2EAGENDATOKEN0123456789/basic.ics';
const SONARR_KEY = '9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b';
const HA_TOKEN = 'ha-e2e-token-0123456789abcdef';
// The fixture's "now": Sonarr dates are shifted so the requested window holds them.
const ANCHOR = Date.parse('2026-12-08T10:30:00Z');
const sonarrFixture = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/sonarr/testdata/calendar.json')
);

const DAY = 86_400_000;
const date = (n: number) =>
	new Date(Date.now() + n * DAY).toISOString().slice(0, 10).replaceAll('-', '');
const iso = (n: number, hh: number) =>
	new Date(
		Date.parse(`${date(n).replace(/(\d{4})(\d\d)(\d\d)/, '$1-$2-$3')}T00:00:00Z`) + hh * 3_600_000
	)
		.toISOString()
		.replace('.000Z', 'Z');

function ical(): string {
	const ev = (...lines: string[]) => ['BEGIN:VEVENT', ...lines, 'END:VEVENT'].join('\r\n');
	return [
		'BEGIN:VCALENDAR',
		'VERSION:2.0',
		'PRODID:-//Fictional Co//Calendar 1.0//EN',
		ev('UID:a', `DTSTART:${date(2)}T180000Z`, 'SUMMARY:Dinner with Marta', 'LOCATION:La Taberna'),
		'END:VCALENDAR',
		''
	].join('\r\n');
}

let servers: http.Server[] = [];
const base = { cal: '', sonarr: '', ha: '' };
let haStatus = 200;

function serve(handler: http.RequestListener): http.Server {
	const s = http.createServer(handler);
	servers.push(s);
	return s;
}

test.beforeAll(async () => {
	const cal = serve((req, res) => {
		if (req.method !== 'GET' || req.url !== ICAL_PATH) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'text/calendar; charset=utf-8' });
		res.end(ical());
	});
	const sonarr = serve((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (req.headers['x-api-key'] !== SONARR_KEY) {
			res.writeHead(401).end();
			return;
		}
		const start = url.searchParams.get('start');
		const delta = start ? Date.parse(start) - ANCHOR : 0;
		const moved = sonarrFixture
			.toString('utf8')
			.replace(/"(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z)"/g, (_, at: string) =>
				JSON.stringify(new Date(Date.parse(at) + delta).toISOString().replace('.000Z', 'Z'))
			);
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(moved);
	});
	const ha = serve((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		if (req.headers.authorization !== `Bearer ${HA_TOKEN}`) {
			res.writeHead(401).end();
			return;
		}
		if (haStatus !== 200 || url.pathname !== '/api/calendars/calendar.bins') {
			res.writeHead(haStatus === 200 ? 404 : haStatus).end('boom');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json' });
		res.end(
			JSON.stringify([
				{
					summary: 'Bin day',
					start: { dateTime: iso(1, 7) },
					end: { dateTime: iso(1, 8) },
					location: 'Street'
				}
			])
		);
	});
	for (const s of servers) await new Promise<void>((r) => s.listen(0, '127.0.0.1', r));
	const origin = (s: http.Server) => `http://127.0.0.1:${(s.address() as AddressInfo).port}`;
	base.cal = origin(cal);
	base.sonarr = origin(sonarr);
	base.ha = origin(ha);
});

test.afterAll(async () => {
	for (const s of servers) await new Promise<void>((r) => s.close(() => r()));
	servers = [];
});

const card = (extra: Record<string, unknown> = {}) => ({
	id: 'cAg',
	type: 'agenda.events',
	w: 2,
	h: 4,
	options: {
		calendar: 'cCal',
		sonarr: 'cSon',
		homeassistant: 'cHa',
		haCalendars: ['calendar.bins'],
		days: 7,
		limit: 20,
		timeZone: 'UTC'
	},
	...extra
});

function board(cards: unknown[]) {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		connections: [
			{ id: 'cCal', integration: 'calendar', name: 'Family', options: {} },
			{ id: 'cSon', integration: 'sonarr', name: 'Shows', options: { url: base.sonarr } },
			{ id: 'cHa', integration: 'homeassistant', name: 'House', options: { url: base.ha } }
		],
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sAg', title: 'Agenda', span: 3, cards }]
			}
		]
	});
}

async function saveSecrets(request: Parameters<typeof seed>[0]) {
	const secrets: [string, string][] = [
		['cCal', base.cal + ICAL_PATH],
		['cSon', SONARR_KEY],
		['cHa', HA_TOKEN]
	];
	for (const [id, value] of secrets) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
		expect(put.ok()).toBe(true);
	}
}

test.beforeEach(async ({ request }) => {
	haStatus = 200;
	await seed(request, board([card()]));
	await saveSecrets(request);
});

test('the Agenda card lists events from the three sources together', async ({ page }) => {
	await page.goto('/');
	const view = page.locator('[data-view="list"]');
	await expect(view.getByRole('heading')).toHaveText(/Agenda/);
	const rows = view.getByRole('listitem');
	await expect(rows.filter({ hasText: 'Dinner with Marta' })).toContainText('Family · La Taberna');
	await expect(rows.filter({ hasText: 'Bin day' })).toContainText('Home Assistant · Street');
	await expect(rows.filter({ hasText: 'Sonarr' }).first()).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(0);
});

test('Home Assistant down: the other rows stay, with one warning row', async ({
	page,
	request
}) => {
	haStatus = 500;
	// Saving the token again makes the card fetch again.
	await saveSecrets(request);
	await page.goto('/');
	const rows = page.locator('[data-view="list"]').getByRole('listitem');
	await expect(rows.nth(0)).toContainText('Home Assistant did not answer');
	await expect(rows.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(rows.filter({ hasText: 'did not answer' })).toHaveCount(1);
	await expect(rows.filter({ hasText: 'Dinner with Marta' })).toBeVisible();
	await expect(rows.filter({ hasText: 'Sonarr' }).first()).toBeVisible();
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card and its warning row speak Spanish', async ({ page, request }) => {
		haStatus = 500;
		await saveSecrets(request);
		await page.goto('/');
		const view = page.locator('[data-view="list"]');
		await expect(view.getByRole('heading')).toHaveText(
			'Agenda (calendario, Sonarr, Radarr, Lidarr, Home Assistant)'
		);
		await expect(view.getByRole('listitem').nth(0)).toContainText('Home Assistant no responde');
	});
});
