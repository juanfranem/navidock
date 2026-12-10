import http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { APIRequestContext } from '@playwright/test';
import { expect, openSettings, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Calendar integration (M11e2) against the real server and a
// local calendar server this file starts, never the network. The address of
// the calendar is a secret: after saving it is nowhere in the page, in
// /api/config or in the exported file.

test.use({ locale: 'en-US', timezoneId: 'UTC', viewport: { width: 1440, height: 900 } });

const TOKEN = 'private-E2ECALENDARTOKEN0123456789';
const PATH = `/cal/${TOKEN}/basic.ics`;

let server: http.Server;
let base: string;
let address: string;
/** What the fake calendar answers with; "gone" is a 404. */
let mode: 'ok' | 'gone' = 'ok';
/** A second calendar (M11e4), with its own token, path and mode. */
const TOKEN2 = 'private-E2ESECONDCALENDARTOKEN987654';
const PATH2 = `/cal/${TOKEN2}/work.ics`;
let address2: string;
let mode2: 'ok' | 'gone' = 'ok';

const DAY = 86_400_000;
/** YYYYMMDD of today + n days, in UTC. */
const date = (n: number) =>
	new Date(Date.now() + n * DAY).toISOString().slice(0, 10).replaceAll('-', '');
/** A UTC date-time of today + n days at hh:00. */
const at = (n: number, hh: number) => `${date(n)}T${String(hh).padStart(2, '0')}0000Z`;

/** A calendar with five upcoming events on distinct days, one cancelled, one repeating. */
function calendar(): string {
	const ev = (...lines: string[]) => ['BEGIN:VEVENT', ...lines, 'END:VEVENT'].join('\r\n');
	return [
		'BEGIN:VCALENDAR',
		'VERSION:2.0',
		'PRODID:-//Fictional Co//Calendar 1.0//EN',
		ev('UID:a', `DTSTART:${at(4, 18)}`, 'SUMMARY:Dinner with Marta', 'LOCATION:La Taberna'),
		ev('UID:b', `DTSTART:${at(2, 10)}`, 'SUMMARY:Team stand-up'),
		ev(
			'UID:c',
			`DTSTART:${at(1, 9)}`,
			`DTEND:${at(1, 10)}`,
			'SUMMARY:Dentist',
			'LOCATION:Main St\\, 4'
		),
		ev('UID:d', `DTSTART;VALUE=DATE:${date(1)}`, "SUMMARY:Ana's birthday"),
		ev('UID:e', `DTSTART:${at(1, 15)}`, 'SUMMARY:Cancelled thing', 'STATUS:CANCELLED'),
		ev('UID:f', `DTSTART:${at(3, 11)}`, 'SUMMARY:Weekly sync', 'RRULE:FREQ=WEEKLY'),
		ev('UID:g', `DTSTART:${at(-30, 11)}`, 'SUMMARY:Long ago'),
		'END:VCALENDAR',
		''
	].join('\r\n');
}

/** The second calendar: two events, one at a place. */
function workCalendar(): string {
	const ev = (...lines: string[]) => ['BEGIN:VEVENT', ...lines, 'END:VEVENT'].join('\r\n');
	return [
		'BEGIN:VCALENDAR',
		'VERSION:2.0',
		'PRODID:-//Fictional Co//Calendar 1.0//EN',
		ev('UID:w1', `DTSTART:${at(2, 8)}`, 'SUMMARY:Quarterly review', 'LOCATION:Room 4'),
		ev('UID:w2', `DTSTART:${at(3, 16)}`, 'SUMMARY:Release party'),
		'END:VCALENDAR',
		''
	].join('\r\n');
}

test.beforeAll(async () => {
	server = http.createServer((req, res) => {
		const second = req.url === PATH2;
		if (
			req.method !== 'GET' ||
			(req.url !== PATH && !second) ||
			(second ? mode2 : mode) === 'gone'
		) {
			res.writeHead(404).end('not found');
			return;
		}
		res.writeHead(200, { 'Content-Type': 'text/calendar; charset=utf-8' });
		res.end(second ? workCalendar() : calendar());
	});
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
	address = base + PATH;
	address2 = base + PATH2;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => server.close(() => resolve()));
});

const EMPTY = JSON.stringify({
	version: SCHEMA_VERSION,
	boards: [
		{
			id: 'bHome',
			slug: 'home',
			title: 'Home',
			sections: [{ id: 'sHome', title: 'Agenda', span: 2, cards: [] }]
		}
	]
});

/** A board with one calendar connection (address saved) and one card. */
async function seedCalendar(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [{ id: 'cCal', integration: 'calendar', name: 'Family', options: {} }],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sHome',
							title: 'Agenda',
							span: 2,
							cards: [
								{
									id: 'cEvents',
									type: 'calendar.events',
									w: 2,
									h: 3,
									options: { calendar: 'cCal', timeZone: 'UTC' }
								}
							]
						}
					]
				}
			]
		})
	);
	const put = await request.put('/api/connections/cCal/secret', { data: { value: address } });
	expect(put.ok()).toBe(true);
}

/** The weekday, day and month of n days from today, as `dayTime`/`day` rows write them. */
function dayText(n: number): string {
	return new Intl.DateTimeFormat('en-US', {
		weekday: 'short',
		day: 'numeric',
		month: 'short',
		timeZone: 'UTC'
	}).format(Date.now() + n * DAY);
}

test('a Calendar connection with a secret address and an events card', async ({
	page,
	request
}) => {
	mode = 'ok';
	await seed(request, EMPTY);
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Calendar (iCal address)' });
	await expect(form).toContainText('Anyone who has it can read the calendar');
	await form.getByLabel('Name', { exact: true }).fill('Family');
	// The address is a visible text box, not a password box.
	const field = form.getByLabel('Calendar address');
	await expect(field).toHaveAttribute('type', 'text');
	await expect(field).toHaveAttribute('autocomplete', 'off');

	// The checks of the server, made while it is typed.
	await field.fill('ftp://calendar.example/x.ics');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toContainText('must be an http:// or https:// address');
	await field.fill('https://user:pass@calendar.example/x.ics');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toContainText('must be an http:// or https:// address');
	await field.fill('https://calendar.example/a b.ics');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toContainText('invalid format');
	await expect(form).toHaveCount(1);

	// A pasted address with spaces around it is trimmed; plain http is warned about.
	await field.fill(`  ${address}\n`);
	await expect(form).toContainText('The calendar will be fetched unencrypted');
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form).toContainText('Connection works');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Calendar (iCal address)');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Upcoming events' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Upcoming events' });
	await expect(card.getByRole('combobox', { name: 'Calendar', exact: true })).toHaveValue(/.+/);
	await expect(card.getByLabel('Days ahead')).toHaveValue('7');
	await expect(card.getByLabel('Events shown')).toHaveValue('8');
	await card.getByLabel('Time zone').fill('UTC');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);

	const puts: string[] = [];
	page.on('request', (r) => {
		if (r.method() === 'PUT' && /\/api\/connections\/[^/]+\/secret$/.test(r.url()))
			puts.push(r.url());
	});
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);
	expect(puts).toHaveLength(1);

	// The events, soonest first, all-day first on their day; cancelled, past
	// and repeating-first-date handled.
	const view = page.locator('[data-view="list"]');
	await expect(view.getByRole('heading')).toHaveText('Upcoming events');
	const items = view.locator('li');
	await expect(items).toHaveCount(5);
	await expect(items.nth(0)).toContainText("Ana's birthday");
	await expect(items.nth(0)).toContainText('Tomorrow');
	await expect(items.nth(1)).toContainText('Dentist');
	await expect(items.nth(1)).toContainText('Main St, 4');
	await expect(items.nth(1)).toContainText('Tomorrow, 9:00 AM');
	await expect(items.nth(2)).toContainText('Team stand-up');
	await expect(items.nth(2)).toContainText(`${dayText(2)}, 10:00 AM`);
	await expect(items.nth(3)).toContainText('Weekly sync');
	await expect(items.nth(4)).toContainText('Dinner with Marta');
	await expect(items.nth(4)).toContainText('La Taberna');
	await expect(items.nth(4)).toContainText(`${dayText(4)}, 6:00 PM`);
	await expect(view).not.toContainText('Cancelled thing');
	await expect(view).not.toContainText('Long ago');
	await expect(view.locator('a')).toHaveCount(0);

	// The address is nowhere: not in the page, the config, its export, the
	// secret's status.
	const config = JSON.parse(await (await request.get('/api/config')).text()) as {
		connections: { id: string }[];
	};
	const id = config.connections[0].id;
	expect(await (await request.get('/api/config')).text()).not.toContain(TOKEN);
	expect(await (await request.get('/api/config')).text()).not.toContain(base);
	const status = await request.get(`/api/connections/${id}/secret`);
	expect(await status.json()).toMatchObject({ set: true, matches: true, plainHttp: true });
	expect(await status.text()).not.toContain(TOKEN);
	await openSettings(page);
	const download = page.waitForEvent('download');
	await page.getByRole('button', { name: 'Export config' }).click();
	const file = await download;
	const exported = await file.createReadStream().then(async (s) => {
		const chunks: Buffer[] = [];
		for await (const c of s) chunks.push(c as Buffer);
		return Buffer.concat(chunks).toString('utf8');
	});
	expect(exported).not.toContain(TOKEN);
	expect(exported).not.toContain(base);

	// Edit the connection: only "Saved · Replace · Remove", the plain-http
	// warning still shows, and the address is nowhere in the page.
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	await list
		.getByTestId('connection')
		.getByRole('button', { name: /Family/ })
		.click();
	const edit = page.getByRole('dialog', { name: 'Edit connection' });
	await expect(edit.getByTestId('secret-field')).toContainText('Saved');
	await expect(edit.getByRole('button', { name: 'Replace' })).toBeVisible();
	await expect(edit.getByRole('button', { name: 'Remove' })).toBeVisible();
	await expect(edit).toContainText('The calendar will be fetched unencrypted');
	await expect(edit.getByLabel('Calendar address')).toHaveCount(0);
	const html = await page.content();
	expect(html).not.toContain(TOKEN);
	expect(html).not.toContain(base);
});

/** Two Calendar connections and a card that names both (M11e4, AC21). */
async function seedTwoCalendars(request: APIRequestContext) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'cFam', integration: 'calendar', name: 'Family', options: {} },
				{ id: 'cWork', integration: 'calendar', name: 'Work', options: {} }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sHome',
							title: 'Agenda',
							span: 2,
							cards: [
								{
									id: 'cEvents',
									type: 'calendar.events',
									w: 2,
									h: 3,
									options: { calendar: 'cFam', calendar2: 'cWork', timeZone: 'UTC' }
								}
							]
						}
					]
				}
			]
		})
	);
	for (const [id, value] of [
		['cFam', address],
		['cWork', address2]
	]) {
		const put = await request.put(`/api/connections/${id}/secret`, { data: { value } });
		expect(put.ok()).toBe(true);
	}
}

test('two calendars on one card: merged with their names, one down gives one warning row', async ({
	page,
	request
}) => {
	mode = 'ok';
	mode2 = 'ok';
	await seedTwoCalendars(request);
	await page.goto('/');
	const view = page.locator('[data-view="list"]');
	const items = view.locator('li');
	// Family: birthday, dentist, stand-up, weekly sync, dinner; Work: review, party.
	await expect(items).toHaveCount(7);
	await expect(items.nth(0)).toContainText("Ana's birthday");
	await expect(items.nth(0)).toContainText('Family');
	await expect(items.filter({ hasText: 'Quarterly review' })).toContainText('Work · Room 4');
	await expect(items.filter({ hasText: 'Release party' })).toContainText('Work');
	await expect(items.filter({ hasText: 'Dentist' })).toContainText('Family · Main St, 4');
	// Sorted by time across both: stand-up and review are on the same day, 08:00 first.
	await expect(items.nth(2)).toContainText('Quarterly review');
	await expect(items.nth(3)).toContainText('Team stand-up');
	await expect(view).not.toContainText('did not answer');
	await expect(view).not.toContainText('Check the calendar address');

	// Work starts answering 404; saving its address again makes the card fetch again.
	mode2 = 'gone';
	const put = await request.put('/api/connections/cWork/secret', { data: { value: address2 } });
	expect(put.ok()).toBe(true);
	await page.reload();
	// Family's five events and one warning row, named after the failing connection.
	await expect(items).toHaveCount(6);
	await expect(items.nth(0)).toContainText('Check the calendar address');
	await expect(items.nth(0)).toContainText('Work');
	await expect(items.nth(0).getByRole('img', { name: 'Warning' })).toBeVisible();
	await expect(items.filter({ hasText: 'Dentist' })).toHaveCount(1);
	await expect(view).not.toContainText('Quarterly review');
	expect(await (await request.get('/api/config')).text()).not.toContain(TOKEN2);
	expect(await page.content()).not.toContain(TOKEN2);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the card, the form and the times are translated', async ({ page, request }) => {
		mode = 'ok';
		await seedCalendar(request);
		await page.goto('/');
		const view = page.locator('[data-view="list"]');
		await expect(view.getByRole('heading')).toHaveText('Próximos eventos');
		const items = view.locator('li');
		await expect(items).toHaveCount(5);
		await expect(items.nth(0)).toContainText("Ana's birthday");
		await expect(items.nth(0)).toContainText('Mañana');
		await expect(items.nth(1)).toContainText('Mañana, 9:00');
		await expect(items.nth(3)).toContainText('Weekly sync');

		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page
			.getByRole('toolbar', { name: 'Modo edición' })
			.getByRole('button', { name: 'Conexiones' })
			.click();
		const list = page.getByRole('dialog', { name: 'Conexiones' });
		await list.getByRole('button', { name: '+ Añadir conexión' }).click();
		const form = page.getByRole('dialog', { name: 'Nueva conexión' });
		await form.getByLabel('Servicio').selectOption({ label: 'Calendario (dirección iCal)' });
		await expect(form.getByLabel('Dirección del calendario')).toHaveAttribute('type', 'text');
		await expect(form).toContainText('Quien la tenga puede leer el calendario');
	});
});
