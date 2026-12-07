import type { Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The built-in YouTube integration against the real server (M7a): the card
// is saved for real; its value is answered by an intercepted /api/values,
// because the feeds come from a fixed external origin (www.youtube.com) that
// no local server can stand in for. Channel ids and titles are invented.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const CHANNEL = 'UCnavidockTestChannelA01';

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
					sections: [{ id: 'sVideos', title: 'Videos', span: 2, cards: [] }]
				}
			]
		})
	);
});

async function addCard(page: Page, entry: string) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'YouTube' })
		.click();
	const dlg = page.getByRole('dialog', { name: 'New card: YouTube' });
	await expect(dlg).toContainText('Copy channel ID');
	await expect(dlg.getByLabel('Videos shown')).toHaveValue('15');
	await expect(dlg.getByLabel('Hide Shorts')).toBeChecked();
	const channels = dlg.getByRole('group', { name: 'Channels' });
	await channels.getByRole('button', { name: '+ Add' }).click();
	await channels.getByLabel('Item 1', { exact: true }).fill(entry);
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
}

test('a YouTube card saved on the real server shows the videos', async ({ page, request }) => {
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				stat: { value: '1', label: 'Fictional Workshop' },
				data: {
					items: [
						{
							title: 'Building a tiny homelab',
							url: 'https://www.youtube.com/watch?v=vidA0000001',
							source: 'Fictional Workshop',
							time: '2026-12-07T10:00:00Z'
						},
						{
							title: 'Rack rebuild, part 2',
							url: 'https://www.youtube.com/watch?v=vidA0000003',
							source: 'Fictional Workshop',
							time: '2026-12-05T12:00:00Z'
						}
					]
				}
			},
			fetchedAt: '2026-12-07T20:00:00Z',
			stale: false,
			error: null
		};
		await route.fulfill({ json: Object.fromEntries(ids.map((id) => [id, value])) });
	});

	await addCard(page, CHANNEL);
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: unknown[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'youtube.videos',
		w: 2,
		h: 4,
		options: { channels: [CHANNEL], limit: 15, hideShorts: true }
	});

	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('link', { name: 'Building a tiny homelab' })).toHaveAttribute(
		'href',
		'https://www.youtube.com/watch?v=vidA0000001'
	);
	await expect(list.getByRole('listitem')).toHaveCount(2);
	await expect(list).toContainText('Fictional Workshop');
});

test('a handle is refused with a translated error', async ({ page, request }) => {
	await addCard(page, '@someone');
	await expect(page.getByTestId('save-problems')).toContainText('invalid format');
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: unknown[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards).toHaveLength(0);
});
