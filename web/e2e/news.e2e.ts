import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { APIRequestContext, Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test, pickCard } from './helpers';

// The built-in News integration against the real server (M4e): the feed is
// served by a local server this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const rss = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/news/testdata/rss2.xml')
);

// M13d1: a feed whose items offer pictures. Two are loadable by the browser;
// the others (http, an IP address, localhost, another port) must never become
// an <img>. Hosts use the reserved .test top-level domain.
const item = (title: string, thumb: string) =>
	`<item><title>${title}</title><link>https://news.example.org/${encodeURIComponent(title)}</link>` +
	`<media:thumbnail url="${thumb}"/></item>`;
const pictureFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/"><channel><title>Picture News</title>
${item('Harbour at dawn', 'https://img.example.org/harbour.png')}
${item('Market day', 'https://cdn.example.org/market.png')}
${item('Plain http picture', 'http://img.example.org/http.png')}
${item('Address picture', 'https://203.0.113.7/address.png')}
${item('Local picture', 'https://localhost/local.png')}
${item('Odd port picture', 'https://img.example.org:8443/port.png')}
</channel></rss>`;

let feedServer: http.Server;
let feedURL: string;
let pictureURL: string;

test.beforeAll(async () => {
	feedServer = http.createServer((req, res) => {
		res.writeHead(200, { 'Content-Type': 'application/rss+xml' });
		res.end(req.url?.startsWith('/pictures') ? pictureFeed : rss);
	});
	await new Promise<void>((resolve) => feedServer.listen(0, '127.0.0.1', resolve));
	const origin = `http://127.0.0.1:${(feedServer.address() as AddressInfo).port}`;
	feedURL = `${origin}/feed.xml`;
	pictureURL = `${origin}/pictures.xml`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => feedServer.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	await seed(
		request,
		JSON.stringify({
			version: 1,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sNews', title: 'Reading', span: 2, cards: [] }]
				}
			]
		})
	);
});

test('a News card saved on the real server shows the feed items', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), 'News');

	const dlg = page.getByRole('dialog', { name: 'New card: News' });
	await expect(dlg.getByLabel('Items shown')).toHaveValue('10');
	const feeds = dlg.getByRole('group', { name: 'Feed addresses' });
	await feeds.getByRole('button', { name: '+ Add' }).click();
	await feeds.getByLabel('Item 1', { exact: true }).fill(feedURL);
	await dlg.getByLabel('Items shown').fill('3');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	// The server accepted and stored the card (first end-to-end save of an
	// integration card).
	const saved = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: unknown[] }[] }[];
	};
	expect(saved.boards[0].sections[0].cards[0]).toMatchObject({
		type: 'news.feed',
		w: 2,
		h: 3,
		options: { sources: [feedURL], limit: 3 }
	});

	const list = page.locator('[data-view="list"]');
	const first = list.getByRole('link', { name: 'Star City' });
	await expect(first).toHaveAttribute(
		'href',
		'http://liftoff.msfc.nasa.gov/news/2003/news-starcity.asp'
	);
	await expect(list.getByRole('listitem')).toHaveCount(3);
	await expect(list).toContainText('Liftoff News');
	// The javascript: link of the third item is dropped; its title stays as text.
	await expect(list.getByText("Astronauts' Dirty Laundry")).toBeVisible();
	await expect(list.getByRole('link', { name: "Astronauts' Dirty Laundry" })).toHaveCount(0);
});

// M13d1: thumbnails. The image hosts are intercepted and answered with a tiny
// local 16x9 image, so no request ever leaves the machine; the tests count what
// the browser asked for.
const PNG = Buffer.from(
	'iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAIAAAC0SDtlAAAAE0lEQVR4nGNocHAgCTGMahgUGgA0/ZABSTGDhQAAAABJRU5ErkJggg==',
	'base64'
);

async function seedPictures(request: APIRequestContext, block: boolean, w = 4) {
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
							id: 'sNews',
							title: 'Reading',
							span: 2,
							cards: [
								{
									id: 'cNews',
									type: 'news.feed',
									w,
									h: 4,
									options: { sources: [pictureURL], limit: 10 }
								}
							]
						}
					]
				}
			]
		})
	);
}

/** Answers the two picture hosts and records every request to a host a feed named. */
async function watchPictureHosts(page: Page) {
	const answered: string[] = [];
	const seen: string[] = [];
	await page.route(/^https:\/\/(img|cdn)\.example.org\//, (route) => {
		answered.push(route.request().url());
		return route.fulfill({ contentType: 'image/png', body: PNG });
	});
	page.on('request', (r) => {
		const host = new URL(r.url()).hostname;
		if (host.endsWith('.example.org') || host === '203.0.113.7' || host === 'localhost')
			seen.push(r.url());
	});
	return { answered, seen };
}

test('a news card shows the pictures the feed offers while remote images are allowed', async ({
	page,
	request
}) => {
	await seedPictures(request, false);
	const { seen } = await watchPictureHosts(page);
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('link', { name: 'Harbour at dawn' })).toBeVisible();
	await expect(list.getByRole('listitem')).toHaveCount(6);
	const imgs = list.locator('img:not(.card-header img)');
	await expect(imgs).toHaveCount(2);
	await expect(imgs.nth(0)).toHaveAttribute('src', 'https://img.example.org/harbour.png');
	await expect(imgs.nth(1)).toHaveAttribute('src', 'https://cdn.example.org/market.png');
	await expect(imgs.nth(0)).toHaveAttribute('alt', '');
	await expect(imgs.nth(0)).toHaveAttribute('loading', 'lazy');
	// No referrer to the image host, and no crossorigin (no CORS request).
	await expect(imgs.nth(0)).toHaveAttribute('referrerpolicy', 'no-referrer');
	await expect(imgs.nth(0)).not.toHaveAttribute('crossorigin');
	for (const i of [0, 1])
		await expect
			.poll(() => imgs.nth(i).evaluate((el: HTMLImageElement) => el.naturalWidth))
			.toBeGreaterThan(0);
	// http, an IP address, localhost and another port never became an image or a request.
	expect(seen.sort()).toEqual([
		'https://cdn.example.org/market.png',
		'https://img.example.org/harbour.png'
	]);
	for (const title of [
		'Plain http picture',
		'Address picture',
		'Local picture',
		'Odd port picture'
	])
		await expect(list.getByRole('link', { name: title })).toBeVisible();
	// The picture sits at the start of its row and inside the card.
	const box = (await imgs.nth(0).boundingBox())!;
	const listBox = (await list.boundingBox())!;
	expect(box.width).toBeCloseTo(96, 0);
	expect(box.x + box.width).toBeLessThan(listBox.x + listBox.width);
});

test('with remote images off a news card has no image and requests nothing', async ({
	page,
	request
}) => {
	await seedPictures(request, true);
	const { answered, seen } = await watchPictureHosts(page);
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	await expect(list.getByRole('link', { name: 'Harbour at dawn' })).toBeVisible();
	await expect(list.getByRole('listitem')).toHaveCount(6);
	await expect(list.locator('img:not(.card-header img)')).toHaveCount(0);
	await page.waitForLoadState('networkidle');
	expect(answered).toEqual([]);
	expect(seen).toEqual([]);
});

test('a news card one column wide shows text only, nothing clipped', async ({ page, request }) => {
	await seedPictures(request, false, 1);
	await watchPictureHosts(page);
	await page.setViewportSize({ width: 600, height: 900 });
	await page.goto('/');
	const list = page.locator('[data-view="list"]');
	const link = list.getByRole('link', { name: 'Harbour at dawn' });
	await expect(link).toBeVisible();
	await expect(list.locator('img:not(.card-header img)').first()).toBeHidden();
	const listBox = (await list.getByRole('list').boundingBox())!;
	const linkBox = (await link.boundingBox())!;
	expect(linkBox.x).toBeCloseTo(listBox.x, 0);
	expect(linkBox.x + linkBox.width).toBeLessThanOrEqual(listBox.x + listBox.width + 1);
});
