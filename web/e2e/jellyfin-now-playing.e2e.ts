import { readFileSync } from 'node:fs';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import path from 'node:path';
import type { Page } from '@playwright/test';
import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// The Jellyfin "now playing" card against the real server (M5b): the
// Jellyfin API is served by a local server this file starts, never the
// network. It answers only GET requests that carry the key the host injects.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const KEY = '0f1e2d3c4b5a69788796a5b4c3d2e1f0';
const testdata = path.join(import.meta.dirname, '../../internal/integration/jellyfin/testdata');
const sessions = readFileSync(path.join(testdata, 'sessions.json'));
const info = readFileSync(path.join(testdata, 'system-info.json'));

let jellyfin: http.Server;
let base: string;
let seen: { method: string; path: string; query: string; auth: string | undefined }[] = [];

test.beforeAll(async () => {
	jellyfin = http.createServer((req, res) => {
		const url = new URL(req.url ?? '/', 'http://localhost');
		seen.push({
			method: req.method ?? '',
			path: url.pathname,
			query: url.search,
			auth: req.headers.authorization
		});
		if (req.headers.authorization !== `MediaBrowser Token="${KEY}"`) {
			res.writeHead(401).end();
			return;
		}
		const body = { '/media/Sessions': sessions, '/media/System/Info': info }[url.pathname];
		if (req.method !== 'GET' || !body) {
			res.writeHead(404).end();
			return;
		}
		res.writeHead(200, { 'Content-Type': 'application/json; charset=utf-8' });
		res.end(body);
	});
	await new Promise<void>((resolve) => jellyfin.listen(0, '127.0.0.1', resolve));
	base = `http://127.0.0.1:${(jellyfin.address() as AddressInfo).port}/media`;
});

test.afterAll(async () => {
	await new Promise<void>((resolve) => jellyfin.close(() => resolve()));
});

test.beforeEach(async ({ request }) => {
	seen = [];
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [{ id: 'sMedia', title: 'Media', span: 2, cards: [] }]
				}
			]
		})
	);
});

async function editCard(page: Page) {
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: now playing' }).click();
	return page.getByRole('dialog', { name: 'Edit card: Jellyfin: now playing' });
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

test('a Jellyfin now playing card: live, private by default', async ({ page }) => {
	const polls: number[] = [];
	page.on('request', (r) => {
		if (new URL(r.url()).pathname === '/api/values') polls.push(Date.now());
	});
	await page.clock.install();
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Jellyfin server' });
	await form.getByLabel('Name', { exact: true }).fill('Living room');
	await form.getByLabel('Server address').fill(base);
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Jellyfin: now playing' })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Jellyfin: now playing' });
	await expect(card.getByLabel('Show user and device names')).not.toBeChecked();
	await expect(card).toContainText('who is watching what');
	await card.getByRole('button', { name: 'Apply' }).click();
	await save(page);

	const view = page.locator('[data-view="progress"]');
	await expect(view.getByRole('heading')).toHaveText('Jellyfin: now playing');
	await expect(view.getByRole('listitem')).toHaveCount(4);
	await expect(view.getByRole('link', { name: 'Harbor Lights · S02E05' })).toHaveAttribute(
		'href',
		`${base}/web/#/details?id=0123456789abcdef0123456789abcdef&serverId=f0e1d2c3b4a5968778695a4b3c2d1e0f`
	);
	await expect(view).toContainText('Android TV');
	await expect(view).toContainText('Finamp');
	await expect(view.getByText('Harbor News 24')).toBeVisible();
	await expect(view.getByRole('progressbar')).toHaveCount(3);
	await expect(
		view.getByRole('progressbar', { name: 'Progress of Harbor Lights · S02E05' })
	).toHaveAttribute('value', '42');
	await expect(view.getByRole('img', { name: 'Paused' })).toHaveCount(1);
	await expect(view.getByRole('img', { name: 'In progress' })).toHaveCount(3);
	await expect(view).toContainText(/Ends in \d+ minutes?/);
	// At the default size nothing is wider than the card: the percentage shows.
	const overflow = await view.evaluate((el) =>
		[...el.querySelectorAll('li')].some((li) => li.scrollWidth > li.clientWidth + 1)
	);
	expect(overflow).toBe(false);
	await expect(view.getByText('42%')).toBeInViewport();
	// User and device names stay on the server while the option is off.
	await expect(view).not.toContainText('Robin');
	await expect(view).not.toContainText('Firefox');

	// A live card on the board: the values poll runs every 30 s, not 60 s.
	const before = polls.length;
	await page.clock.runFor(31_000);
	await expect.poll(() => polls.length).toBeGreaterThan(before);

	let edit = await editCard(page);
	await edit.getByLabel('Show user and device names').check();
	await edit.getByRole('button', { name: 'Apply' }).click();
	await save(page);
	await expect(view).toContainText("Robin · Robin's living room TV");
	await expect(view).toContainText('Sam · Firefox');

	// The stat variant counts the streams and, with no label of its own,
	// is named after the card type.
	edit = await editCard(page);
	await edit.getByLabel('Style').selectOption('stat');
	await edit.getByRole('button', { name: 'Apply' }).click();
	await save(page);
	const stat = page.getByTestId('integration-value');
	await expect(stat).toContainText('4');
	await expect(stat).toContainText('Jellyfin: now playing');

	expect(seen.filter((r) => r.path === '/media/Sessions').length).toBeGreaterThan(0);
	for (const r of seen) {
		expect(r).toMatchObject({ method: 'GET', auth: `MediaBrowser Token="${KEY}"` });
		if (r.path === '/media/Sessions') expect(r.query).toBe('?activeWithinSeconds=960');
	}
});
