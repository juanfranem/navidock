import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in AEMET integration against the real server (M4f): the
// connection and its key are saved for real; the card's value is answered by
// an intercepted /api/values, so nothing reaches AEMET.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = 'e2e-aemet-test-key';

test.beforeEach(async ({ request }) => {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sWeather', title: 'Weather', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('an AEMET connection with its key and a forecast card', async ({ page, request }) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				stat: { value: '16', unit: '°C', label: 'Cádiz', condition: 'rain' },
				data: {
					place: 'Cádiz',
					days: [{ date: '2026-12-07', condition: 'rain', min: 9, max: 16, precipProb: 90 }]
				}
			},
			fetchedAt: '2026-12-07T10:00:00Z',
			stale: false,
			error: null
		};
		await route.fulfill({ json: Object.fromEntries(ids.map((id) => [id, value])) });
	});

	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();

	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'AEMET OpenData account' });
	await expect(form).toContainText('AEMET OpenData account');
	await expect(form).toContainText('Keys expire after 3 months');
	await expect(form.getByLabel('Skip TLS certificate verification')).toHaveCount(0);
	await form.getByLabel('Name', { exact: true }).fill('My AEMET');
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText(
		'AEMET OpenData account · https://opendata.aemet.es'
	);
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'AEMET forecast' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: AEMET forecast' });
	await expect(card.getByLabel('AEMET account')).toHaveValue(/.+/);
	await card.getByRole('combobox', { name: 'Municipality' }).fill('11012');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);

	const secretPut = page.waitForRequest(
		(r) => r.method() === 'PUT' && /\/api\/connections\/[^/]+\/secret$/.test(r.url())
	);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	const put = await secretPut;
	expect(put.postDataJSON()).toEqual({ value: KEY });
	expect((await put.response())?.status()).toBe(200);
	await expect(toolbar).toHaveCount(0);

	// Stored for real, and the key is not in the document.
	const res = await request.get('/api/config');
	const text = await res.text();
	expect(text).not.toContain(KEY);
	const saved = JSON.parse(text) as {
		connections: { id: string; integration: string; name: string }[];
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	const conn = saved.connections[0];
	expect(conn).toMatchObject({ integration: 'aemet', name: 'My AEMET' });
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'aemet.forecast',
		options: { connection: conn.id, municipality: '11012' }
	});
	const status = (await (await request.get(`/api/connections/${conn.id}/secret`)).json()) as {
		set: boolean;
		matches: boolean;
	};
	expect(status).toMatchObject({ set: true, matches: true });

	const forecast = page.locator('[data-view="forecast"]');
	await expect(forecast.getByRole('heading', { name: 'Cádiz' })).toBeVisible();
	await expect(forecast).toContainText('16°');
});

// M13c AC3 and AC8: the municipality is picked by name (the code is stored),
// and the hourly and warnings cards render from canned values.
const doc = (cards: unknown[]) => ({
	version: SCHEMA_VERSION,
	connections: [{ id: 'k1', integration: 'aemet', name: 'My AEMET', options: {} }],
	boards: [
		{
			id: 'bHome',
			slug: 'home',
			title: 'Home',
			sections: [{ id: 'sWeather', title: 'Weather', span: 2, cards }]
		}
	]
});

test('pick the municipality by name, typing a code still works', async ({ page, request }) => {
	await seed(request, JSON.stringify(doc([])));
	const lists: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/integrations/aemet/municipalities')) lists.push(r.url());
	});
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Weather' })).toBeVisible();
	expect(lists, 'the list is not loaded with the page').toHaveLength(0);

	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'AEMET forecast' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: AEMET forecast' });
	const field = card.getByRole('combobox', { name: 'Municipality' });
	await field.fill('CADIZ');
	await expect(field).toHaveAttribute('aria-expanded', 'true');
	await expect(
		card.getByRole('listbox', { name: 'Matching municipalities' }).getByRole('option').first()
	).toContainText('Cádiz');
	await field.press('ArrowDown');
	await field.press('ArrowUp');
	await field.press('Enter');
	await expect(field).toHaveValue('Cádiz');
	expect(lists).toHaveLength(1);
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);

	// A name that matches nothing says so; a typed code still works.
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'AEMET forecast' })
		.click();
	const second = page.getByRole('dialog', { name: 'New card: AEMET forecast' });
	await second.getByRole('combobox', { name: 'Municipality' }).fill('qqqqq');
	await expect(
		second.getByRole('status').filter({ hasText: 'No municipality matches' })
	).toBeVisible();
	await second.getByRole('combobox', { name: 'Municipality' }).fill('28079');
	await second.getByRole('button', { name: 'Apply' }).click();
	await expect(second).toHaveCount(0);

	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: { type: string; options: { municipality: string } }[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards.map((c) => c.options.municipality)).toEqual([
		'11012',
		'28079'
	]);
});

test('the hourly and warnings cards render', async ({ page, request }) => {
	await seed(
		request,
		JSON.stringify(
			doc([
				{
					id: 'cHour',
					type: 'aemet.hourly',
					w: 2,
					h: 3,
					options: { connection: 'k1', municipality: '11012', hours: 24 }
				},
				{
					id: 'cWarn',
					type: 'aemet.warnings',
					w: 2,
					h: 2,
					options: { connection: 'k1', area: '61' }
				}
			])
		)
	);
	const ok = (value: unknown) => ({
		value,
		fetchedAt: '2026-12-07T19:00:00Z',
		stale: false,
		error: null
	});
	await page.route('**/api/values*', async (route) => {
		const hourly = ok({
			stat: { value: '14', unit: '°C', label: 'Cádiz', condition: 'rain' },
			data: {
				items: [
					{ title: 'Rain', titleKey: 'cond.rain', source: '20:00 · 14 °C · 10 %' },
					{ title: 'Clear', titleKey: 'cond.clear', source: '21:00 · 15 °C · 10 %' }
				]
			}
		});
		const warnings = ok({
			stat: { value: '1' },
			data: {
				items: [
					{
						title: 'Lluvias',
						source: 'Litoral gaditano',
						summary: '2026-12-08 06:00 → 2026-12-08 18:00',
						level: 'warning'
					}
				]
			}
		});
		await route.fulfill({ json: { cHour: hourly, cWarn: warnings } });
	});
	await page.goto('/');
	const cards = page.locator('[data-view="list"]');
	await expect(cards).toHaveCount(2);
	await expect(cards.nth(0)).toContainText('Rain');
	await expect(cards.nth(0)).toContainText('14 °C · 10 %');
	await expect(cards.nth(0)).toContainText('21:00');
	await expect(cards.nth(1)).toContainText('AEMET weather warnings');
	await expect(cards.nth(1)).toContainText('Lluvias');
	await expect(cards.nth(1)).toContainText('Litoral gaditano');
});
