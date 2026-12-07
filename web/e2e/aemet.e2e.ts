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
	await card.getByLabel('Municipality code').fill('11012');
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
