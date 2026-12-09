import type { APIRequestContext, Page } from '@playwright/test';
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

test('a legacy /c/ address is refused with a translated error', async ({ page, request }) => {
	await addCard(page, 'https://www.youtube.com/c/someone');
	await expect(page.getByTestId('save-problems')).toContainText('invalid format');
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: unknown[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards).toHaveLength(0);
});

// M7f: Google Takeout subscriptions.csv, read in the browser. Files are
// generated here with invented ids (UC + 22 characters).
const id = (n: number) => `UCnavidockTakeoutChan${String(n).padStart(3, '0')}`;

async function openNewCard(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'YouTube' })
		.click();
	return page.getByRole('dialog', { name: 'New card: YouTube' });
}

async function importCsv(page: Page, csv: string) {
	const chooser = page.waitForEvent('filechooser');
	await page.getByRole('button', { name: 'Import from Google Takeout' }).click();
	await (
		await chooser
	).setFiles({ name: 'subscriptions.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
}

test('a Takeout subscriptions.csv fills the channels and saves only the ids', async ({
	page,
	request
}) => {
	const uploads: string[] = [];
	page.on('request', (r) => {
		if (r.method() !== 'GET') uploads.push(`${r.method()} ${r.url()}`);
	});
	const dlg = await openNewCard(page);
	await expect(dlg).toContainText('only the channel IDs are kept');
	const csv =
		'\uFEFFID del canal,URL del canal,Título del canal\r\n' +
		`${id(1)},http://www.youtube.com/channel/${id(1)},Taller Ficticio\r\n` +
		`${id(2)},http://www.youtube.com/channel/${id(2)},"Racks, cables y más"\r\n` +
		`${id(1)},http://www.youtube.com/channel/${id(1)},Taller Ficticio\r\n`;
	await importCsv(page, csv);
	await expect(dlg.getByRole('status')).toHaveText('Channels added: 2.');
	const channels = dlg.getByRole('group', { name: 'Channels' });
	await expect(channels.getByLabel('Item 1', { exact: true })).toHaveValue(id(1));
	await expect(channels.getByLabel('Item 2', { exact: true })).toHaveValue(id(2));
	expect(uploads).toEqual([]);

	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: { options: unknown }[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards[0].options).toMatchObject({
		channels: [id(1), id(2)]
	});
});

test('a Takeout import stops at 50 channels and says how many did not fit', async ({ page }) => {
	const dlg = await openNewCard(page);
	const channels = dlg.getByRole('group', { name: 'Channels' });
	await channels.getByRole('button', { name: '+ Add' }).click();
	await channels.getByLabel('Item 1', { exact: true }).fill(CHANNEL);
	const rows = Array.from({ length: 52 }, (_, i) => `${id(i)},u,t`).join('\n');
	await importCsv(page, `Channel Id,Channel Url,Channel Title\n${CHANNEL},u,t\n${rows}\n`);
	await expect(dlg.getByRole('status')).toHaveText(
		'Channels added: 49. Already listed: 1. Not added, over the limit of 50: 3.'
	);
	await expect(channels.getByRole('textbox')).toHaveCount(50);
	await expect(channels.getByLabel('Item 1', { exact: true })).toHaveValue(CHANNEL);
	await expect(channels.getByLabel('Item 50', { exact: true })).toHaveValue(id(48));
	await expect(channels.getByRole('button', { name: '+ Add' })).toBeDisabled();
});

test('a file that is not a Takeout export leaves the list unchanged', async ({ page }) => {
	const dlg = await openNewCard(page);
	await importCsv(page, 'name,age\nalice,3\n');
	await expect(dlg.getByRole('status')).toHaveText(
		'No channel IDs found in this file. Choose the subscriptions file of your Takeout export.'
	);
	await expect(dlg.getByRole('group', { name: 'Channels' }).getByRole('textbox')).toHaveCount(0);
});

test('cancelling the file picker keeps the card form open', async ({ page }) => {
	const dlg = await openNewCard(page);
	const channels = dlg.getByRole('group', { name: 'Channels' });
	await channels.getByRole('button', { name: '+ Add' }).click();
	await channels.getByLabel('Item 1', { exact: true }).fill(CHANNEL);
	// Browsers fire a bubbling "cancel" on the file input when the picker is dismissed.
	await dlg
		.locator('input[type="file"]')
		.evaluate((el) => el.dispatchEvent(new Event('cancel', { bubbles: true })));
	await expect(dlg).toBeVisible();
	await expect(channels.getByLabel('Item 1', { exact: true })).toHaveValue(CHANNEL);
});

// M7e: thumbnails. i.ytimg.com is intercepted and answered with a tiny local
// 16x9 image, so no request ever leaves the machine; the counter proves whether
// the browser asked for one at all.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAIAAAC0SDtlAAAAE0lEQVR4nGNocHAgCTGMahgUGgA0/ZABSTGDhQAAAABJRU5ErkJggg==',
	'base64'
);
const thumbUrl = (id: string) => `https://i.ytimg.com/vi/${id}/mqdefault.jpg`;

async function seedThumbs(
	request: APIRequestContext,
	{ block, w, span }: { block: boolean; w: number; span: number }
) {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			...(block ? { settings: { blockRemoteIcons: true } } : {}),
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sVideos',
							title: 'Videos',
							span,
							cards: [
								{
									id: 'cVideos',
									type: 'youtube.videos',
									w,
									h: 4,
									options: { channels: [CHANNEL], limit: 15, hideShorts: true }
								}
							]
						}
					]
				}
			]
		})
	);
}

async function routeThumbs(page: Page): Promise<string[]> {
	const requested: string[] = [];
	await page.route('https://i.ytimg.com/**', (route) => {
		requested.push(route.request().url());
		return route.fulfill({ contentType: 'image/png', body: PNG });
	});
	await page.route('**/api/values*', async (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const value = {
			value: {
				data: {
					items: [
						{
							title: 'Building a tiny homelab',
							url: 'https://www.youtube.com/watch?v=vidA0000001',
							source: 'Fictional Workshop',
							time: '2026-12-07T10:00:00Z',
							image: thumbUrl('vidA0000001')
						},
						{
							title: 'A video without a thumbnail',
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
	return requested;
}

test('thumbnails load from i.ytimg.com while remote images are allowed', async ({
	page,
	request
}) => {
	await seedThumbs(request, { block: false, w: 4, span: 2 });
	const requested = await routeThumbs(page);
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('link', { name: 'A video without a thumbnail' })).toBeVisible();
	const img = list.locator('img');
	await expect(img).toHaveCount(1);
	await expect(img).toHaveAttribute('src', thumbUrl('vidA0000001'));
	await expect(img).toHaveAttribute('alt', '');
	await expect(img).toHaveAttribute('loading', 'lazy');
	// Fixed 16:9 size from the attributes: no layout shift when it arrives.
	await expect(img).toHaveAttribute('width', '96');
	await expect(img).toHaveAttribute('height', '54');
	await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(16);
	expect(requested).toEqual([thumbUrl('vidA0000001')]);
	const box = (await img.boundingBox())!;
	const listBox = (await list.boundingBox())!;
	expect(box.width).toBeCloseTo(96, 0);
	expect(box.height).toBeCloseTo(54, 0);
	expect(box.x + box.width).toBeLessThan(listBox.x + listBox.width);
	// The title sits right of the thumbnail.
	const title = (await list.getByRole('link', { name: 'Building a tiny homelab' }).boundingBox())!;
	expect(title.x).toBeGreaterThanOrEqual(box.x + box.width);

	// Turning the setting off in the edit draft hides them at once.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Dashboard settings' }).click();
	const dlg = page.getByRole('dialog', { name: 'Dashboard settings' });
	await dlg.getByLabel('Load icons from other sites').setChecked(false);
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(page.locator('[data-view="list"] img')).toHaveCount(0);
});

test('with remote images off no thumbnail is requested', async ({ page, request }) => {
	await seedThumbs(request, { block: true, w: 2, span: 2 });
	const requested = await routeThumbs(page);
	const seen: string[] = [];
	page.on('request', (r) => {
		if (new URL(r.url()).hostname === 'i.ytimg.com') seen.push(r.url());
	});
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('link', { name: 'Building a tiny homelab' })).toBeVisible();
	await expect(list.locator('img')).toHaveCount(0);
	// Edit mode keeps them off too.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	await page.waitForLoadState('networkidle');
	expect(requested).toEqual([]);
	expect(seen).toEqual([]);
});

test('a narrow card hides the thumbnail and keeps the text', async ({ page, request }) => {
	await seedThumbs(request, { block: false, w: 1, span: 1 });
	await routeThumbs(page);
	await page.setViewportSize({ width: 600, height: 900 });
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	const link = list.getByRole('link', { name: 'Building a tiny homelab' });
	await expect(link).toBeVisible();
	const listBox = (await list.getByRole('list').boundingBox())!;
	expect(listBox.width).toBeLessThan(256);
	await expect(list.locator('img')).toBeHidden();
	const linkBox = (await link.boundingBox())!;
	expect(linkBox.x).toBeCloseTo(listBox.x, 0);
});

test('a thumbnail that fails to load is dropped', async ({ page, request }) => {
	await seedThumbs(request, { block: false, w: 4, span: 2 });
	await routeThumbs(page);
	// Registered last, so it wins over the image answer of routeThumbs.
	const failed: string[] = [];
	await page.route('https://i.ytimg.com/**', (route) => {
		failed.push(route.request().url());
		return route.fulfill({ status: 404, body: '' });
	});
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect.poll(() => failed).toEqual([thumbUrl('vidA0000001')]);
	await expect(list.locator('img')).toHaveCount(0);
	await expect(list.getByRole('link', { name: 'Building a tiny homelab' })).toBeVisible();
});
