import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in GitHub releases card against the real server (M20a): the
// connection (token left empty: it is optional) and the card are saved for
// real; the card's value is answered by an intercepted /api/values, so
// nothing reaches GitHub.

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
					sections: [{ id: 'sApps', title: 'Apps', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('a GitHub releases card with repositories and no token', async ({ page, request }) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				data: {
					items: [
						{
							title: 'jellyfin/jellyfin',
							url: 'https://github.com/jellyfin/jellyfin/releases/latest',
							source: 'v10.10.3',
							time: '2026-12-05T10:00:00Z'
						},
						{
							title: 'acme/no-releases',
							url: 'https://github.com/acme/no-releases/releases/latest',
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
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'GitHub' });
	await form.getByLabel('Name', { exact: true }).fill('GitHub');
	await expect(form).toContainText('Access token (optional)');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('GitHub · https://api.github.com');
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'GitHub releases' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: GitHub releases' });
	const repos = card.getByRole('group', { name: 'Repositories' });
	await repos.getByRole('button', { name: '+ Add' }).click();
	await repos.getByLabel('Item 1', { exact: true }).fill('jellyfin/jellyfin');
	await repos.getByRole('button', { name: '+ Add' }).click();
	await repos.getByLabel('Item 2', { exact: true }).fill('acme/no-releases');
	await card.getByRole('button', { name: 'Apply' }).click();
	await expect(card).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(toolbar).toHaveCount(0);

	const saved = (await (await request.get('/api/config')).json()) as {
		connections: { id: string; integration: string }[];
		boards: { sections: { cards: { type: string; options: unknown }[] }[] }[];
	};
	expect(saved.connections[0].integration).toBe('github');
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'github.releases',
		options: {
			connection: saved.connections[0].id,
			repos: ['jellyfin/jellyfin', 'acme/no-releases']
		}
	});

	const rows = page.locator('[data-view="list"]');
	await expect(rows).toContainText('jellyfin/jellyfin');
	await expect(rows).toContainText('v10.10.3');
	await expect(rows).toContainText('acme/no-releases');
	await expect(rows.getByRole('link', { name: /jellyfin\/jellyfin/ })).toHaveAttribute(
		'href',
		'https://github.com/jellyfin/jellyfin/releases/latest'
	);
});
