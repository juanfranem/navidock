import type { APIRequestContext, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, seed, test, pickCard } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// 2026-03-08 14:05:09 UTC, a Sunday.
const NOW = new Date('2026-03-08T14:05:09Z');

interface TestCard {
	id: string;
	type: string;
	w?: number;
	h?: number;
	options: Record<string, unknown>;
}

function doc(cards: TestCard[]): string {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		boards: [
			{
				id: 'b1',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 's1',
						title: 'Widgets',
						span: 4,
						cards: cards.map((c) => ({ w: 2, h: 1, ...c }))
					}
				]
			}
		]
	});
}

async function serverCards(request: APIRequestContext): Promise<TestCard[]> {
	const body = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: TestCard[] }[] }[];
	};
	return body.boards[0].sections[0].cards;
}

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function pickType(page: Page, name: RegExp) {
	await page.getByRole('button', { name: '+ Add card' }).first().click();
	await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), name);
}

test('clock shows the time of its zone and moves on without reloading (AC4)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'cMad',
				type: 'clock',
				options: { timeZone: 'Europe/Madrid', hour: '24', label: 'Madrid' }
			},
			{
				id: 'cTok',
				type: 'clock',
				options: { timeZone: 'Asia/Tokyo', hour: '12', showSeconds: true, showDate: false }
			}
		])
	);
	await page.clock.install({ time: NOW });
	await page.goto('/');
	const madrid = page.getByTestId('clock').nth(0);
	const tokyo = page.getByTestId('clock').nth(1);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:05');
	await expect(madrid.getByTestId('clock-date')).toHaveText('Sunday, March 8');
	await expect(madrid).toContainText('Madrid');
	await expect(tokyo.getByTestId('clock-time')).toHaveText(/^11:05:09\sPM$/);
	await expect(tokyo.getByTestId('clock-date')).toHaveCount(0);

	await page.clock.runFor(2000);
	await expect(tokyo.getByTestId('clock-time')).toHaveText(/^11:05:11\sPM$/);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:05');
	await page.clock.runFor(60_000);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:06');
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the clock follows the interface language', async ({ page, request }) => {
		await seed(request, doc([{ id: 'c1', type: 'clock', options: { timeZone: 'UTC' } }]));
		await page.clock.install({ time: NOW });
		await page.goto('/');
		await expect(page.getByTestId('clock-date')).toHaveText(/domingo, 8 de marzo/);
	});
});

test('a saved zone the browser does not know shows an error, not a broken board (AC5)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{ id: 'bad', type: 'clock', options: { timeZone: 'Mars/Olympus' } },
			{ id: 'n1', type: 'note', options: { text: 'Still here' } }
		])
	);
	await page.goto('/');
	await expect(page.getByTestId('clock-error')).toHaveText('Unknown time zone: Mars/Olympus');
	await expect(page.getByTestId('note-text')).toHaveText('Still here');
});

test('the form refuses a time zone the browser does not know (AC5)', async ({ page, request }) => {
	await seed(request, doc([]));
	await startEditing(page);
	await pickType(page, /Clock and date/);
	const dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByLabel('Time zone').fill('Mars/Olympus');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('This browser does not know that time zone.')).toBeVisible();
	await dlg.getByLabel('Time zone').fill('Europe Madrid');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('invalid format')).toBeVisible();
	await dlg.getByLabel('Time zone').fill('Europe/Madrid');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);
});

test('a note is plain text with its line breaks, never HTML (AC6)', async ({ page, request }) => {
	const text = '<img src=x onerror="window.__pwned=1">\nsecond <b>line</b>';
	await seed(request, doc([{ id: 'n1', type: 'note', options: { title: 'Todo', text } }]));
	await page.goto('/');
	const note = page.getByTestId('note');
	await expect(note.getByTestId('note-text')).toHaveText(text);
	await expect(note).toContainText('Todo');
	await expect(note.locator('img, b')).toHaveCount(0);
	await expect(note.getByTestId('note-text')).toHaveCSS('white-space', 'pre-wrap');
	expect(await page.evaluate(() => (window as { __pwned?: number }).__pwned)).toBeUndefined();
});

test('a long note scrolls inside its card (AC6)', async ({ page, request }) => {
	const text = Array.from({ length: 60 }, (_, i) => `line ${i + 1}`).join('\n');
	await seed(request, doc([{ id: 'n1', type: 'note', h: 2, options: { text } }]));
	await page.goto('/');
	const p = page.getByTestId('note-text');
	const sizes = await p.evaluate((el) => ({ client: el.clientHeight, scroll: el.scrollHeight }));
	expect(sizes.scroll).toBeGreaterThan(sizes.client);
	await expect(page.getByTestId('note')).toBeInViewport();
	const card = await page.getByTestId('card').boundingBox();
	expect(card!.height).toBeLessThan(400);
});

test('both types are added, edited and removed in edit mode, with no value request (AC7)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await startEditing(page);

	await pickType(page, /Clock and date/);
	let dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByLabel('Time zone').fill('Europe/Madrid');
	await dlg.getByLabel('Hour format').selectOption('24');
	await dlg.getByLabel('Show the date').uncheck();
	await dlg.getByLabel('Show seconds').check();
	await dlg.getByLabel('Label', { exact: true }).fill('Spain');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await pickType(page, /^Note/);
	dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toBeVisible();
	await dlg.getByLabel('Title').fill('Reminder');
	await dlg.getByLabel('Text').fill('Buy milk\nCall mum');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{
			type: 'clock',
			options: {
				timeZone: 'Europe/Madrid',
				hour: '24',
				showDate: false,
				showSeconds: true,
				label: 'Spain'
			}
		},
		{ type: 'note', options: { title: 'Reminder', text: 'Buy milk\nCall mum' } }
	]);
	await expect(page.getByTestId('clock-time')).toBeVisible();
	await expect(page.getByTestId('note-text')).toHaveText('Buy milk\nCall mum');

	// Edit both.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Spain', exact: true }).first().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Time zone')).toHaveValue('Europe/Madrid');
	await dlg.getByLabel('Time zone').fill('Asia/Tokyo');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Reminder', exact: true }).first().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Text')).toHaveValue('Buy milk\nCall mum');
	await dlg.getByLabel('Text').fill('Done');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{ type: 'clock', options: { timeZone: 'Asia/Tokyo' } },
		{ type: 'note', options: { text: 'Done' } }
	]);

	// Remove both.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	for (const name of ['Spain', 'Reminder']) {
		await page.getByRole('button', { name, exact: true }).first().click();
		page.once('dialog', (d) => void d.accept());
		await page
			.getByRole('dialog', { name: 'Edit card' })
			.getByRole('button', { name: 'Delete card' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toEqual([]);

	expect(valueRequests).toEqual([]);
});

const links = (n: number) =>
	Array.from({ length: n }, (_, i) => ({
		label: `Service ${i + 1} with a rather long name`,
		url: `http://svc${i + 1}.lan/`,
		icon: i === 0 ? '🎬' : undefined
	}));

test('bookmarks render each link as an anchor and keep icons local when remote ones are off (M11b AC3)', async ({
	page,
	request
}) => {
	const raw = JSON.parse(
		doc([
			{
				id: 'bk',
				type: 'bookmarks',
				options: {
					title: 'Media',
					links: [
						{ label: 'Jellyfin', url: 'http://jf.lan/', icon: '🎬' },
						{
							label: 'Radarr',
							url: 'http://radarr.lan:7878/',
							icon: 'https://icons.example/radarr.png'
						},
						{ label: 'Sonarr', url: 'http://sonarr.lan/' }
					]
				}
			}
		])
	) as { settings?: Record<string, unknown> };
	raw.settings = { blockRemoteIcons: true };
	await seed(request, JSON.stringify(raw));
	const images: string[] = [];
	page.on('request', (r) => {
		if (r.url().startsWith('https://icons.example/')) images.push(r.url());
	});
	await page.goto('/');
	const card = page.getByTestId('bookmarks');
	await expect(card).toContainText('Media');
	const jf = card.getByRole('link', { name: 'Jellyfin' });
	await expect(jf).toHaveAttribute('href', 'http://jf.lan/');
	await expect(jf).not.toHaveAttribute('target', /.+/);
	await expect(jf.locator('.icon')).toHaveText('🎬');
	await expect(card.getByRole('link', { name: 'Radarr' }).locator('.icon')).toHaveText('R');
	await expect(card.getByRole('link', { name: 'Sonarr' }).locator('.icon')).toHaveText('S');
	await expect(card.locator('img')).toHaveCount(0);
	expect(images).toEqual([]);
});

test('a long list scrolls inside a 2x1 and a 1-column card without clipping labels (M11b)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{ id: 'wide', type: 'bookmarks', w: 2, h: 1, options: { title: 'Wide', links: links(20) } },
			{ id: 'thin', type: 'bookmarks', w: 1, h: 1, options: { title: 'Thin', links: links(20) } }
		])
	);
	await page.goto('/');
	const lists = page.getByTestId('bookmarks-list');
	await expect(lists).toHaveCount(2);
	for (let i = 0; i < 2; i++) {
		const m = await lists.nth(i).evaluate((el) => {
			const labels = [...el.querySelectorAll<HTMLElement>('.label')];
			return {
				client: el.clientHeight,
				scroll: el.scrollHeight,
				// A label wraps rather than being cut: it never overflows its own box.
				cutLabels: labels.filter((l) => l.scrollWidth > l.clientWidth).length
			};
		});
		expect(m.scroll).toBeGreaterThan(m.client);
		expect(m.cutLabels).toBe(0);
		await expect(lists.nth(i)).toBeInViewport();
	}
	const cards = page.getByTestId('bookmarks');
	for (let i = 0; i < 2; i++) {
		const box = (await cards.nth(i).boundingBox())!;
		expect(box.height).toBeLessThan(300);
	}
});

test('bookmarks are added, edited, reordered and removed in edit mode, with no value request (M11b AC4, AC5)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await startEditing(page);
	await pickType(page, /Bookmarks/);
	let dlg = page.getByRole('dialog', { name: 'New card' });

	// An empty first row is refused with per-row errors; a bad scheme too.
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toHaveCount(2);
	await dlg.getByLabel('Label', { exact: true }).fill('Jellyfin');
	await dlg.getByLabel('URL', { exact: true }).fill('javascript:alert(1)');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('must be an http:// or https:// address')).toBeVisible();
	await dlg.getByLabel('URL', { exact: true }).fill('http://jf.lan');
	await dlg.getByLabel('Title').fill('Media');

	// Two more rows, reordered with the keyboard.
	await dlg.getByRole('button', { name: 'Add link' }).click();
	await dlg.getByLabel('Label', { exact: true }).nth(1).fill('Radarr');
	await dlg.getByLabel('URL', { exact: true }).nth(1).fill('http://radarr.lan');
	await dlg.getByRole('button', { name: 'Add link' }).click();
	await dlg.getByLabel('Label', { exact: true }).nth(2).fill('Sonarr');
	await dlg.getByLabel('URL', { exact: true }).nth(2).fill('http://sonarr.lan');
	await dlg.getByRole('button', { name: 'Move link 3 up' }).focus();
	await page.keyboard.press('Enter');
	// Focus follows the moved row, so the same key moves it again.
	await page.keyboard.press('Enter');
	await expect(dlg.getByLabel('Label', { exact: true }).nth(0)).toHaveValue('Sonarr');
	await expect(dlg.getByRole('button', { name: 'Move link 1 up' })).toBeDisabled();
	await dlg.getByRole('button', { name: 'Remove link 2' }).click();
	await expect(dlg.getByLabel('Label', { exact: true })).toHaveCount(2);
	// Focus stays in the list after a row is removed (keyboard users).
	await expect(dlg.getByLabel('Label', { exact: true }).nth(1)).toBeFocused();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{
			type: 'bookmarks',
			options: {
				title: 'Media',
				links: [
					{ label: 'Sonarr', url: 'http://sonarr.lan' },
					{ label: 'Radarr', url: 'http://radarr.lan' }
				]
			}
		}
	]);
	await expect(page.getByTestId('bookmarks').locator('.label')).toHaveText(['Sonarr', 'Radarr']);

	// Edit.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Media', exact: true }).first().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Label', { exact: true }).nth(1)).toHaveValue('Radarr');
	await dlg.getByLabel('Label', { exact: true }).nth(1).fill('Radarr 4K');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{ options: { links: [{ label: 'Sonarr' }, { label: 'Radarr 4K' }] } }
	]);

	// Remove.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Media', exact: true }).first().click();
	page.once('dialog', (d) => void d.accept());
	await page
		.getByRole('dialog', { name: 'Edit card' })
		.getByRole('button', { name: 'Delete card' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toEqual([]);
	expect(valueRequests).toEqual([]);
});

test('the form refuses a 21st link (M11b AC4)', async ({ page, request }) => {
	await seed(
		request,
		doc([{ id: 'bk', type: 'bookmarks', options: { title: 'Full', links: links(19) } }])
	);
	await startEditing(page);
	await page.getByRole('button', { name: 'Full', exact: true }).first().click();
	const dlg = page.getByRole('dialog', { name: 'Edit card' });
	const add = dlg.getByRole('button', { name: 'Add link' });
	await expect(dlg.getByLabel('Label', { exact: true })).toHaveCount(19);
	await add.click();
	await expect(dlg.getByLabel('Label', { exact: true })).toHaveCount(20);
	await expect(add).toBeDisabled();
	await expect(dlg.getByText('A card holds at most 20 links.')).toBeVisible();
});

// --- M11c: web search card ---

/** Answers every request that leaves NaviDock's own server, and records it. */
async function fakeWeb(page: Page) {
	const seen: { url: string; referer?: string }[] = [];
	await page.context().route(
		(u) => u.hostname !== '127.0.0.1' && u.hostname !== 'localhost',
		(route) => {
			seen.push({ url: route.request().url(), referer: route.request().headers()['referer'] });
			return route.fulfill({ contentType: 'text/html', body: '<title>engine</title>' });
		}
	);
	return seen;
}

test('search opens the engine in a new tab with the encoded text, and nothing reaches NaviDock (M11c AC4, AC5, AC6)', async ({
	page,
	request,
	baseURL
}) => {
	await seed(request, doc([{ id: 'q', type: 'search', options: {} }]));
	const seen = await fakeWeb(page);
	const own: string[] = [];
	page.on('request', (r) => {
		if (r.url().startsWith(baseURL!)) own.push(`${r.method()} ${r.url()} ${r.postData() ?? ''}`);
	});
	const res = await page.goto('/');
	// The policy is the board's usual one (the console guard fails on any violation).
	expect(res?.headers()['content-security-policy']).toContain("form-action 'self'");
	expect(res?.headers()['content-security-policy']).toContain("connect-src 'self'");

	const input = page.getByRole('searchbox', { name: 'Search the web' });
	await input.fill('a&b c#d%e ñ');
	own.length = 0;
	const popup = page.waitForEvent('popup');
	await page.getByRole('button', { name: 'Search', exact: true }).click();
	const tab = await popup;
	await tab.waitForLoadState();
	expect(tab.url()).toBe('https://duckduckgo.com/?q=a%26b%20c%23d%25e%20%C3%B1');
	expect(await tab.evaluate(() => window.opener === null)).toBe(true);
	expect(seen).toEqual([{ url: tab.url(), referer: undefined }]);
	await expect(input).toHaveValue('');
	await expect(page).toHaveURL('/');

	// The text went straight to the engine: no request to the server carries it,
	// and nothing is kept in the browser's storage.
	expect(own.filter((r) => /a%26b|a&b|%C3%B1|ñ/.test(r))).toEqual([]);
	const stored = await page.evaluate(() =>
		JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)])
	);
	expect(stored).not.toMatch(/a&b|ñ/);
});

test('search: Enter opens it, blank text does nothing, the same tab can be used (M11c AC5)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'q',
				type: 'search',
				options: {
					engine: 'custom',
					url: 'http://search.test/find/%s?x=1',
					newTab: false,
					placeholder: 'Find it'
				}
			}
		])
	);
	const seen = await fakeWeb(page);
	let popups = 0;
	page.on('popup', () => popups++);
	await page.goto('/');
	const input = page.getByRole('searchbox', { name: 'Find it' });
	await expect(input).toHaveAttribute('placeholder', 'Find it');
	await input.fill('   ');
	await input.press('Enter');
	await page.getByRole('button', { name: 'Search', exact: true }).click();
	await page.waitForTimeout(300);
	expect(seen).toEqual([]);
	expect(popups).toBe(0);
	await expect(page).toHaveURL('/');

	await input.fill('hello world');
	await input.press('Enter');
	await page.waitForURL('http://search.test/find/hello%20world?x=1');
	expect(popups).toBe(0);
});

test('search fits a 1-column card and a phone screen without clipping (M11c)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'q',
				type: 'search',
				w: 1,
				options: { placeholder: 'A rather long hint that does not fit in the box at all' }
			}
		])
	);
	for (const size of [
		{ width: 1440, height: 900 },
		{ width: 375, height: 812 },
		{ width: 320, height: 640 }
	]) {
		await page.setViewportSize(size);
		await page.goto('/');
		const card = page.getByTestId('search');
		const input = page.getByTestId('search-input');
		const go = page.getByTestId('search-submit');
		await expect(go).toBeInViewport({ ratio: 1 });
		await expect(input).toBeInViewport({ ratio: 1 });
		const m = await card.evaluate((el) => {
			const box = (e: Element) => {
				const r = e.getBoundingClientRect();
				return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width };
			};
			return {
				overflowX: el.scrollWidth > el.clientWidth,
				overflowY: el.scrollHeight > el.clientHeight,
				card: box(el),
				input: box(el.querySelector('input')!),
				go: box(el.querySelector('button')!)
			};
		});
		expect(m.overflowX).toBe(false);
		expect(m.overflowY).toBe(false);
		expect(m.input.width).toBeGreaterThan(40);
		expect(m.go.right).toBeLessThanOrEqual(m.card.right);
		// Side by side, or the button under the box in the narrowest card: never overlapping.
		expect(m.input.right <= m.go.left || m.input.bottom <= m.go.top).toBe(true);
		expect(m.go.bottom).toBeLessThanOrEqual(m.card.bottom);
	}
});

test('search is added, edited and removed in edit mode, and does not search there (M11c AC7)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	const seen = await fakeWeb(page);
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await startEditing(page);
	await pickType(page, /Web search/);
	let dlg = page.getByRole('dialog', { name: 'New card' });

	// The address field is only for a custom engine.
	await expect(dlg.getByLabel('Search engine')).toHaveValue('duckduckgo');
	await expect(dlg.getByLabel('Search address')).toHaveCount(0);
	await dlg.getByLabel('Search engine').selectOption('custom');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toBeVisible();
	await expect(dlg.getByText(/Write %s where the search text goes/)).toBeVisible();
	for (const bad of [
		'javascript:alert(%s)',
		'http://example.com/',
		'http://%s.example.com/',
		'http://u:p@example.com/?q=%s'
	]) {
		await dlg.getByLabel('Search address').fill(bad);
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg.getByText(/exactly once after the host/)).toBeVisible();
	}
	await dlg.getByLabel('Search address').fill('https://search.test/?q=%s');
	await dlg.getByLabel('Placeholder text').fill('Find it');
	await dlg.getByLabel('Open in a new tab').uncheck();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{
			type: 'search',
			options: {
				engine: 'custom',
				url: 'https://search.test/?q=%s',
				newTab: false,
				placeholder: 'Find it'
			}
		}
	]);
	await expect(page.getByRole('searchbox', { name: 'Find it' })).toBeVisible();

	// Edit: in edit mode the card is a button that opens its form, not a search box.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	// The card shows its real body (M22k), inert: there is no input to type in.
	await expect(page.locator('[inert] [data-testid="search-input"]')).toHaveCount(1);
	await page.getByRole('button', { name: 'Web search', exact: true }).last().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Search address')).toHaveValue('https://search.test/?q=%s');
	await expect(dlg.getByLabel('Open in a new tab')).not.toBeChecked();
	await dlg.getByLabel('Search engine').selectOption('kagi');
	await expect(dlg.getByLabel('Search address')).toHaveCount(0);
	await dlg.getByLabel('Open in a new tab').check();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	const [card] = await serverCards(request);
	// Only the engine is kept: the old address and the defaults are not stored.
	expect(card.options).toEqual({ engine: 'kagi', placeholder: 'Find it' });

	// Remove.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Web search', exact: true }).last().click();
	page.once('dialog', (d) => void d.accept());
	await page
		.getByRole('dialog', { name: 'Edit card' })
		.getByRole('button', { name: 'Delete card' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toEqual([]);
	expect(valueRequests).toEqual([]);
	expect(seen).toEqual([]);
});

test.describe('search in Spanish', () => {
	test.use({ locale: 'es-ES' });
	test('has Spanish labels', async ({ page, request }) => {
		await seed(request, doc([{ id: 'q', type: 'search', options: {} }]));
		await page.goto('/');
		await expect(page.getByRole('searchbox', { name: 'Buscar en la web' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Buscar', exact: true })).toBeVisible();
	});
});
