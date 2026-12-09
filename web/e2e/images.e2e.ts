import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in container image releases integration against the real server
// (M20e): the card is saved for real; its value is answered by an intercepted
// /api/values, so nothing reaches a registry.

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
					sections: [{ id: 'sImages', title: 'Updates', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('an image releases card with no connection shows one row per image with its tag', async ({
	page,
	request
}) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				data: {
					items: [
						{
							title: 'nginx',
							url: 'https://hub.docker.com/_/nginx',
							source: '1.27.3',
							time: '2026-12-05T10:00:00Z'
						},
						{
							title: 'ghcr.io/home-assistant/home-assistant',
							url: 'https://ghcr.io/home-assistant/home-assistant',
							source: '2024.12.2'
						},
						{
							title: 'acme/private-app',
							url: 'https://hub.docker.com/r/acme/private-app',
							source: '—',
							level: 'warning'
						}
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
		.getByRole('button', { name: 'Container image releases' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Container image releases' });
	await expect(card.getByLabel('Account')).toHaveCount(0);
	const images = card.getByRole('group', { name: 'Images' });
	await images.getByRole('button', { name: '+ Add' }).click();
	await images.getByLabel('Item 1', { exact: true }).fill('nginx');
	await images.getByRole('button', { name: '+ Add' }).click();
	await images.getByLabel('Item 2', { exact: true }).fill('ghcr.io/home-assistant/home-assistant');
	await images.getByRole('button', { name: '+ Add' }).click();
	await images.getByLabel('Item 3', { exact: true }).fill('acme/private-app');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'images.releases',
		options: { images: ['nginx', 'ghcr.io/home-assistant/home-assistant', 'acme/private-app'] }
	});

	const rows = page.locator('[data-view="list"]');
	await expect(rows).toContainText('nginx');
	await expect(rows).toContainText('1.27.3');
	await expect(rows).toContainText('ghcr.io/home-assistant/home-assistant');
	await expect(rows).toContainText('2024.12.2');
	await expect(rows).toContainText('acme/private-app');
});
