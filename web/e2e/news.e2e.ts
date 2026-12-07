import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import { expect, seed, test } from './helpers';

// The built-in News integration against the real server (M4e): the feed is
// served by a local server this file starts, never the network.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const rss = readFileSync(
	path.join(import.meta.dirname, '../../internal/integration/news/testdata/rss2.xml')
);
let feedServer: http.Server;
let feedURL: string;

test.beforeAll(async () => {
	feedServer = http.createServer((_req, res) => {
		res.writeHead(200, { 'Content-Type': 'application/rss+xml' });
		res.end(rss);
	});
	await new Promise<void>((resolve) => feedServer.listen(0, '127.0.0.1', resolve));
	feedURL = `http://127.0.0.1:${(feedServer.address() as AddressInfo).port}/feed.xml`;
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
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'News' })
		.click();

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
