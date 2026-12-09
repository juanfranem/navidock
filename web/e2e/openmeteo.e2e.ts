import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in Open-Meteo integration against the real server (M11d): the
// card is saved for real; its value is answered by an intercepted
// /api/values, so nothing reaches Open-Meteo.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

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

test('an Open-Meteo forecast card with coordinates and no connection', async ({
	page,
	request
}) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				stat: { value: '12', unit: '°C', label: 'Madrid', condition: 'overcast' },
				data: {
					place: 'Madrid',
					days: [{ date: '2026-12-08', condition: 'overcast', min: 3, max: 12, precipProb: 10 }]
				}
			},
			fetchedAt: '2026-12-08T10:00:00Z',
			stale: false,
			error: null
		};
		await route.fulfill({ json: Object.fromEntries(ids.map((id) => [id, value])) });
	});

	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Open-Meteo forecast' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Open-Meteo forecast' });
	await expect(card.getByLabel('Account')).toHaveCount(0);
	await card.getByLabel('Place name').fill('Madrid');
	await card.getByLabel('Latitude').fill('40.4168');
	await card.getByLabel('Longitude').fill('-3.7038');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);

	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'openmeteo.forecast',
		options: { name: 'Madrid', latitude: '40.4168', longitude: '-3.7038' }
	});

	const forecast = page.locator('[data-view="forecast"]');
	await expect(forecast.getByRole('heading', { name: 'Madrid' })).toBeVisible();
	await expect(forecast).toContainText('12°');
});

test('an Open-Meteo air quality card shows each band as text', async ({ page }) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				stat: { value: '34', label: 'Madrid' },
				data: {
					items: [
						{ title: 'Air quality', titleKey: 'aqiFair', source: 'AQI 34' },
						{ title: 'PM2.5', source: '9.7 µg/m³' },
						{ title: 'UV index', titleKey: 'uvHigh', source: '6.4', level: 'warning' }
					]
				}
			},
			fetchedAt: '2026-12-08T10:00:00Z',
			stale: false,
			error: null
		};
		await route.fulfill({ json: Object.fromEntries(ids.map((id) => [id, value])) });
	});

	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Open-Meteo air quality & UV' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Open-Meteo air quality & UV' });
	await card.getByLabel('Place name').fill('Madrid');
	await card.getByLabel('Latitude').fill('40.4168');
	await card.getByLabel('Longitude').fill('-3.7038');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	const list = page.locator('[data-view="list"]');
	await expect(list).toContainText('Air quality: fair');
	await expect(list).toContainText('AQI 34');
	await expect(list).toContainText('PM2.5');
	await expect(list).toContainText('UV index: high');
});
