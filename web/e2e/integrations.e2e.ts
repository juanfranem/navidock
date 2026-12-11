import type { Page, Route } from '@playwright/test';
import { expect, SCHEMA_VERSION, test, pickCard, setSize } from './helpers';

// These tests answer /api/integrations, /api/values and /api/config
// themselves, to cover every field type and view (M4c spec). news.e2e.ts
// runs a built-in integration against the real server.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const catalog = {
	contract: 1,
	integrations: [
		{
			id: 'demo',
			category: 'info',
			version: '1.0.0',
			contract: 1,
			cards: [
				{
					type: 'demo.news',
					labelKey: 'news',
					view: 'list',
					stat: true,
					ttlSec: 600,
					w: 2,
					h: 2,
					fields: [
						{ key: 'label', type: 'text', labelKey: 'f.label', required: true, maxLength: 20 },
						{
							key: 'feeds',
							type: 'list',
							labelKey: 'f.feeds',
							items: 'url',
							maxItems: 2,
							required: true
						},
						{ key: 'count', type: 'number', labelKey: 'f.count', min: 1, max: 10, default: 5 },
						{
							key: 'mode',
							type: 'select',
							labelKey: 'f.mode',
							choices: [
								{ value: 'top', labelKey: 'c.top' },
								{ value: 'new', labelKey: 'c.new' }
							],
							default: 'top'
						},
						{ key: 'summary', type: 'boolean', labelKey: 'f.summary', helpKey: 'f.summaryHelp' },
						{ key: 'site', type: 'url', labelKey: 'f.site' }
					]
				},
				{
					type: 'demo.weather',
					labelKey: 'weather',
					view: 'forecast',
					stat: false,
					ttlSec: 1800,
					w: 2,
					h: 2,
					fields: [{ key: 'place', type: 'text', labelKey: 'f.place', required: true }]
				}
			],
			i18n: {
				en: {
					news: 'News',
					weather: 'Weather',
					'f.label': 'Title',
					'f.feeds': 'Feeds',
					'f.count': 'Items',
					'f.mode': 'Order',
					'c.top': 'Top',
					'c.new': 'Newest',
					'f.summary': 'Show summaries',
					'f.summaryHelp': 'Under each title',
					'f.site': 'Site',
					'f.place': 'Place'
				},
				es: { news: 'Noticias' }
			}
		}
	]
};

const news = { label: 'Tech', feeds: ['https://a.lan/feed'], count: 5, mode: 'top' };

function makeDoc() {
	return {
		version: SCHEMA_VERSION,
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 'sGrid',
						title: 'Grid',
						span: 2,
						cards: [
							{
								id: 'cLink',
								type: 'link',
								w: 1,
								h: 1,
								options: { label: 'Router', url: 'http://192.168.1.1' }
							},
							{ id: 'cNews', type: 'demo.news', w: 2, h: 2, options: news },
							{ id: 'cWeather', type: 'demo.weather', w: 2, h: 2, options: { place: 'Madrid' } },
							{ id: 'cStat', type: 'demo.news', w: 1, h: 1, variant: 'stat', options: news },
							{ id: 'cGone', type: 'gone', w: 1, h: 1, options: {} }
						]
					},
					{
						id: 'sList',
						title: 'Rows',
						span: 1,
						layout: 'list',
						cards: [{ id: 'cRow', type: 'demo.news', w: 1, h: 1, options: news }]
					}
				]
			},
			{
				id: 'bPlain',
				slug: 'plain',
				title: 'Plain',
				sections: [
					{
						id: 'sPlain',
						title: '',
						span: 1,
						cards: [
							{
								id: 'cPve',
								type: 'link',
								w: 1,
								h: 1,
								options: { label: 'PVE', url: 'https://pve.lan' }
							}
						]
					}
				]
			}
		]
	};
}

const at = '2026-01-01T00:00:00Z';
const listValue = (items: unknown[], stat?: unknown) => ({
	value: { ...(stat ? { stat } : {}), data: { items } },
	fetchedAt: at,
	stale: false,
	error: null
});

function values() {
	const fiveMinAgo = new Date(Date.now() - 5 * 60_000).toISOString();
	return {
		cNews: listValue([
			{ title: '<b>Bold</b> news', url: 'https://a.lan/1', source: 'A Feed', time: fiveMinAgo },
			{ title: 'No link here', url: 'javascript:alert(1)' }
		]),
		cWeather: {
			value: {
				data: {
					place: 'Madrid',
					days: [
						{ date: '2026-01-01', condition: 'rain', min: 3, max: 11, precipProb: 80 },
						{ date: '2026-01-02', condition: 'clear', min: -1, max: 9 }
					]
				}
			},
			fetchedAt: at,
			stale: false,
			error: null
		},
		cStat: listValue([], { value: '3', unit: 'new', label: 'Tech', condition: 'rain' }),
		cRow: listValue([{ title: 'First story' }], { value: '7', unit: 'new', label: 'Tech' })
	};
}

interface Mock {
	valueCalls: string[];
	puts: unknown[];
	/** Lets held /api/values requests answer (see `hold`). */
	release: () => void;
}

/** Answers the integration and config endpoints; `hold` keeps /api/values waiting. */
async function mock(
	page: Page,
	opts: { catalog?: unknown; doc?: unknown; values?: unknown; hold?: boolean } = {}
): Promise<Mock> {
	let doc: unknown = opts.doc ?? makeDoc();
	let etag = 1;
	let release!: () => void;
	const gate = opts.hold ? new Promise<void>((r) => (release = r)) : Promise.resolve();
	const m: Mock = { valueCalls: [], puts: [], release: () => release?.() };
	await page.route('**/api/integrations', (route) =>
		route.fulfill({ json: opts.catalog ?? catalog })
	);
	await page.route('**/api/values*', async (route: Route) => {
		m.valueCalls.push(route.request().url());
		await gate;
		await route.fulfill({ json: opts.values ?? values() });
	});
	await page.route('**/api/config', async (route) => {
		const req = route.request();
		if (req.method() === 'PUT') {
			doc = JSON.parse(req.postData() ?? '{}') as unknown;
			m.puts.push(doc);
			etag++;
		}
		await route.fulfill({ json: doc, headers: { ETag: `"${etag}"` } });
	});
	return m;
}

test.describe('views', () => {
	test('list, forecast and stat cards show their values as text', async ({ page }) => {
		const m = await mock(page);
		await page.goto('/');

		const list = page.locator('[data-view="list"]').first();
		const link = list.getByRole('link', { name: '<b>Bold</b> news' });
		await expect(link).toHaveAttribute('href', 'https://a.lan/1');
		await expect(link).toHaveAttribute('rel', 'noopener noreferrer');
		await expect(list.locator('b')).toHaveCount(0);
		await expect(list).toContainText('A Feed · 5 minutes ago');
		await expect(list.getByText('No link here')).toBeVisible();
		await expect(list.getByRole('link', { name: 'No link here' })).toHaveCount(0);
		await expect(list.getByRole('heading', { name: 'News' })).toBeVisible();

		const forecast = page.locator('[data-view="forecast"]');
		await expect(forecast.getByRole('heading', { name: 'Madrid' })).toBeVisible();
		await expect(forecast.getByRole('listitem')).toHaveCount(2);
		await expect(forecast.getByRole('img', { name: 'Rain' })).toBeVisible();
		await expect(forecast.getByRole('img', { name: 'Clear' })).toBeVisible();
		await expect(forecast.getByRole('listitem').first()).toContainText('11°');
		await expect(forecast.getByRole('listitem').first()).toContainText('3°');
		await expect(forecast.getByRole('listitem').first()).toContainText('80%');
		await expect(forecast.locator('svg[aria-hidden="true"]:not(.card-header svg)')).toHaveCount(2);

		const stat = page.locator('.cell[data-variant="stat"]');
		await expect(stat).toContainText('3');
		await expect(stat).toContainText('new');
		await expect(stat).toContainText('Tech');
		await expect(stat.getByRole('img', { name: 'Rain' })).toBeVisible();

		// List sections show the stat summary as one row.
		const row = page.locator('.section[data-layout="list"] [data-testid="integration"]');
		await expect(row).toContainText('7');
		await expect(row).toContainText('Tech');

		await expect(page.getByText('Unsupported card type: gone')).toBeVisible();
		expect(m.valueCalls.length).toBeGreaterThan(0);
	});

	test('one request with the integration card ids only', async ({ page }) => {
		const m = await mock(page);
		await page.goto('/');
		await expect(page.getByTestId('integration-value').first()).toBeVisible();
		expect(m.valueCalls).toHaveLength(1);
		const url = new URL(m.valueCalls[0]);
		expect([...url.searchParams.keys()]).toEqual(['cards']);
		expect(url.searchParams.get('cards')?.split(',').sort()).toEqual([
			'cNews',
			'cRow',
			'cStat',
			'cWeather'
		]);
	});

	test('a board without integration cards asks for no values', async ({ page }) => {
		const m = await mock(page);
		await page.goto('/b/plain');
		await expect(page.getByRole('link', { name: 'PVE' })).toBeVisible();
		await page.waitForTimeout(500);
		expect(m.valueCalls).toHaveLength(0);
	});
});

test.describe('states', () => {
	test('loading, stale, errors with and without a value', async ({ page }) => {
		const v = values();
		const m = await mock(page, {
			hold: true,
			values: {
				cNews: {
					value: null,
					fetchedAt: null,
					stale: false,
					error: { code: 'upstream_status', status: 503, at }
				},
				cWeather: { value: null, fetchedAt: null, stale: false, error: { code: 'weird_new', at } },
				cStat: { ...v.cStat, stale: true },
				cRow: { ...v.cRow, error: { code: 'upstream_timeout', at } }
			}
		});
		await page.goto('/');
		await expect(page.getByTestId('integration-loading')).toHaveCount(4);
		await expect(page.getByTestId('integration').first()).toHaveAttribute('aria-busy', 'true');
		m.release();
		await expect(page.getByTestId('integration-loading')).toHaveCount(0);

		const newsCard = page.locator('[data-view="list"]').first();
		await expect(newsCard.getByTestId('integration-error')).toHaveText(
			'The service answered with error 503'
		);
		await expect(newsCard.getByTestId('integration-value')).toHaveCount(0);

		await expect(
			page.locator('[data-view="forecast"]').getByTestId('integration-error')
		).toHaveText('Something went wrong getting the data');

		const stale = page.locator('.cell[data-variant="stat"]');
		await expect(stale).toContainText('Tech');
		await expect(stale.getByTestId('integration-error')).toHaveCount(0);

		const row = page.locator('.section[data-layout="list"] [data-testid="integration"]');
		await expect(row.getByTestId('integration-value')).toHaveCSS('opacity', '0.75');
		await expect(row.getByTestId('integration-error')).toHaveText(
			'The service took too long to answer'
		);
	});
});

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

type SavedDoc = ReturnType<typeof makeDoc>;

test.describe('editing', () => {
	test('"Add card" asks for the type when there are integrations', async ({ page }) => {
		await mock(page);
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(picker.getByRole('button')).toHaveText([
			/Link/,
			/Clock and date/,
			/Countdown/,
			/Embedded page/,
			/Note/,
			/Bookmarks/,
			/Web search/,
			/^\s*Demo/,
			'Cancel'
		]);
		await pickCard(picker, /Link/);
		await expect(page.getByRole('dialog', { name: 'New card' })).toBeVisible();
	});

	test('the picker groups by category and searches (M16c)', async ({ page }) => {
		const plugin = {
			id: 'extra',
			version: '1',
			contract: 1,
			cards: [{ ...catalog.integrations[0].cards[0], type: 'extra.tool', labelKey: 'tool' }],
			i18n: { en: { tool: 'Gadget' } }
		};
		await mock(page, {
			catalog: { contract: 1, integrations: [catalog.integrations[0], plugin] }
		});
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(picker.getByRole('heading', { level: 3 })).toHaveText([
			'News, weather and calendars',
			'Other'
		]);
		const search = picker.getByRole('searchbox', { name: 'Search card types' });
		await expect(search).toBeFocused();
		await search.fill('  gAdGeT ');
		await expect(picker.getByRole('heading', { level: 3 })).toHaveText(['Other']);
		await expect(picker.getByRole('button', { name: /Link/ })).toHaveCount(0);
		await search.fill('nothing like this');
		await expect(picker.getByText('No card matches')).toBeVisible();
		await search.fill('');
		await expect(picker.getByRole('button', { name: /Link/ })).toBeVisible();
		await search.fill('weather');
		await pickCard(picker, 'Weather');
		await expect(page.getByRole('dialog', { name: 'New card' })).toBeVisible();
	});

	test('the picker asks for the service, then shows its cards with pictures (M22h)', async ({
		page
	}) => {
		const spec = catalog.integrations[0].cards[0];
		const arr = {
			id: 'sonarr',
			version: '1',
			contract: 1,
			category: 'arr',
			cards: [
				{ ...spec, type: 'sonarr.queue', labelKey: 'queue' },
				{ ...spec, type: 'sonarr.calendar', labelKey: 'calendar' }
			],
			i18n: { en: { queue: 'Sonarr: queue', calendar: 'Sonarr: calendar' } }
		};
		const plugin = {
			id: 'extra',
			version: '1',
			contract: 1,
			cards: [
				{ ...spec, type: 'extra.tool', labelKey: 'tool' },
				{ ...spec, type: 'extra.more', labelKey: 'more' }
			],
			i18n: { en: { tool: 'Gadget', more: 'Gizmo' } }
		};
		const doc = {
			...makeDoc(),
			connections: [{ id: 'k1', integration: 'sonarr', name: 'Main', options: {} }]
		};
		await mock(page, {
			doc,
			catalog: { contract: 1, integrations: [catalog.integrations[0], arr, plugin] }
		});
		const pictures: string[] = [];
		page.on('request', (r) => {
			if (/\/sonarr\.\w+\.[^/]+\.png$/.test(r.url())) pictures.push(new URL(r.url()).pathname);
		});
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });

		// Step 1: services with their card count; the one with a connection is marked.
		const sonarr = picker.locator('button.svc[data-service-id="sonarr"]');
		await expect(sonarr).toContainText('2 cards');
		await expect(sonarr).toContainText('Connected');
		await expect(picker.locator('button.svc[data-service-id="extra"]')).not.toContainText(
			'Connected'
		);
		expect(pictures).toEqual([]);

		// Step 2: only that service's cards, each with its picture.
		await sonarr.click();
		await expect(picker.locator('button.card')).toHaveText([/Sonarr: queue/, /Sonarr: calendar/]);
		await expect(picker.getByRole('button', { name: /Gadget/ })).toHaveCount(0);
		const img = picker.locator('button.card img').first();
		await expect(img).toHaveAttribute(
			'src',
			/^http:\/\/127\.0\.0\.1:\d+\/_app\/immutable\/assets\/sonarr\.queue\..+\.png$/
		);
		await expect.poll(() => pictures.length).toBeGreaterThan(0);
		await picker.getByRole('button', { name: 'Back' }).click();

		// A card without a picture shows the service's logo or glyph instead.
		await picker.locator('button.svc[data-service-id="extra"]').click();
		await expect(picker.locator('button.card')).toHaveText([/Gadget/, /Gizmo/]);
		await expect(picker.locator('button.card img[src$=".png"]')).toHaveCount(0);
		await expect(picker.locator('button.card .tile')).toHaveCount(2);
		await pickCard(picker, 'Gizmo');
		await expect(page.getByRole('dialog', { name: 'New card: Gizmo' })).toBeVisible();
	});

	/** Services for the navigation tests: many with two cards, one with a single card. */
	function navCatalog() {
		const spec = catalog.integrations[0].cards[0];
		const svc = (id: string, labels: Record<string, string>) => ({
			id,
			version: '1',
			contract: 1,
			category: 'arr',
			cards: Object.keys(labels).map((k) => ({ ...spec, type: `${id}.${k}`, labelKey: k })),
			i18n: { en: labels }
		});
		const many = Array.from({ length: 30 }, (_, i) =>
			svc(`svc${String(i).padStart(2, '0')}`, { a: `Alpha ${i}`, b: `Beta ${i}` })
		);
		return {
			contract: 1,
			integrations: [catalog.integrations[0], ...many, svc('solo', { only: 'Solo thing' })]
		};
	}

	test('Back keeps the scroll; Escape closes (M22h AC5)', async ({ page }) => {
		await mock(page, { catalog: navCatalog() });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		const search = picker.getByRole('searchbox');
		const list = picker.locator('.list');
		// Changing step must not close and reopen the modal (focus would leave it).
		await picker.evaluate((d) => {
			(window as unknown as { closes: number }).closes = 0;
			d.addEventListener('close', () => (window as unknown as { closes: number }).closes++);
		});
		const closes = () => page.evaluate(() => (window as unknown as { closes: number }).closes);
		await picker.locator('button.svc[data-service-id="svc25"]').scrollIntoViewIfNeeded();
		const before = await list.evaluate((el) => el.scrollTop);
		expect(before).toBeGreaterThan(0);
		await picker.locator('button.svc[data-service-id="svc25"]').click();
		await picker.getByRole('button', { name: 'Alpha 25' }).waitFor();
		await page.keyboard.press('Tab');
		await expect(picker.getByRole('button', { name: 'Back' })).toBeFocused();
		await page.keyboard.press('Enter');
		await expect(search).toBeFocused();
		await expect.poll(() => list.evaluate((el) => el.scrollTop)).toBe(before);
		expect(await closes()).toBe(0);
		await page.keyboard.press('Escape');
		await expect(picker).toHaveCount(0);
	});

	test('a service with one card skips step 2 (M22h AC6)', async ({ page }) => {
		await mock(page, { catalog: navCatalog() });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(picker.locator('button.svc[data-service-id="solo"]')).toContainText('1 card');
		await picker.locator('button.svc[data-service-id="solo"]').click();
		await expect(page.getByRole('dialog', { name: 'New card: Solo thing' })).toBeVisible();
	});

	test('typing a card name lists the cards directly (M22h AC7)', async ({ page }) => {
		await mock(page, { catalog: navCatalog() });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await picker.getByRole('searchbox').fill('beta 7');
		await expect(picker.locator('button.svc')).toHaveCount(0);
		await expect(picker.locator('button.card')).toHaveText([/Beta 7/]);
		await picker.locator('button.card').click();
		await expect(page.getByRole('dialog', { name: 'New card: Beta 7' })).toBeVisible();
	});

	test('the step change moves the focus to its title and follows motion (M22h AC9)', async ({
		page
	}) => {
		await page.emulateMedia({ reducedMotion: 'no-preference' });
		await mock(page, { catalog: navCatalog() });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		const step = () =>
			picker.locator('.step').evaluate((el) => getComputedStyle(el).animationDuration);
		expect(await step()).toBe('0.2s');
		await picker.locator('button.svc[data-service-id="svc01"]').click();
		const heading = picker.getByRole('heading', { name: 'Cards of Svc01' });
		await expect(heading).toBeFocused();
		await page.emulateMedia({ reducedMotion: 'reduce' });
		expect(await step()).toBe('0s');
	});

	test('the dashboard in view mode requests no card picture (M22h AC8)', async ({ page }) => {
		await mock(page);
		const pictures: string[] = [];
		page.on('request', (r) => {
			if (/\/assets\/[\w-]+\.[\w-]+\.[\w-]+\.png$/.test(r.url())) pictures.push(r.url());
		});
		await page.goto('/');
		await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
		await page.waitForLoadState('networkidle');
		expect(pictures).toEqual([]);
	});

	test('without integrations "Add card" still offers the host cards', async ({ page }) => {
		await mock(page, { catalog: { contract: 1, integrations: [] } });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(picker.getByRole('button')).toHaveText([
			/Link/,
			/Clock and date/,
			/Countdown/,
			/Embedded page/,
			/Note/,
			/Bookmarks/,
			/Web search/,
			'Cancel'
		]);
		await pickCard(picker, /Link/);
		await expect(page.getByRole('dialog', { name: 'New card' })).toBeVisible();
	});

	test('the generated form validates and saves canonical options', async ({ page }) => {
		const m = await mock(page);
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), 'News');

		const dlg = page.getByRole('dialog', { name: 'New card: News' });
		await expect(dlg.getByLabel('Items')).toHaveValue('5');
		await expect(dlg.getByLabel('Order')).toHaveValue('top');
		await expect(dlg.getByLabel('Show summaries')).not.toBeChecked();
		await expect(dlg.getByText('Under each title')).toBeVisible();
		await expect(dlg.getByLabel('Style')).toHaveValue('compact');
		await expect(dlg.getByLabel('Style').locator('option')).toHaveText(['Compact', 'Glance']);
		await expect(dlg.getByRole('radio', { name: '2 × 2' })).toBeChecked();

		// Errors show after the first Apply, then follow the input.
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg.getByLabel('Title')).toHaveAttribute('aria-invalid', 'true');
		await expect(dlg.locator('.error')).toHaveText(['required', 'required']);
		await dlg.getByLabel('Title').fill('Daily');
		await expect(dlg.locator('.error')).toHaveText(['required']);

		const feeds = dlg.getByRole('group', { name: 'Feeds' });
		await feeds.getByRole('button', { name: '+ Add' }).click();
		await feeds.getByLabel('Item 1', { exact: true }).fill('ftp://nope');
		await expect(dlg.locator('.error')).toHaveText(['must be an http:// or https:// address']);
		await feeds.getByLabel('Item 1', { exact: true }).fill(' https://b.lan/rss ');
		await feeds.getByRole('button', { name: '+ Add' }).click();
		await expect(feeds.getByRole('button', { name: '+ Add' })).toBeDisabled();
		await feeds.getByRole('button', { name: 'Remove item 2' }).click();
		await dlg.getByLabel('Items').fill('11');
		await expect(dlg.locator('.error')).toHaveText(['out of range']);
		await dlg.getByLabel('Items').fill('8');
		await dlg.getByLabel('Order').selectOption('new');
		await dlg.getByLabel('Style').selectOption('stat');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg).toHaveCount(0);
		await save(page);

		const saved = m.puts.at(-1) as SavedDoc;
		const added = saved.boards[0].sections[0].cards.at(-1)!;
		expect(added).toMatchObject({ type: 'demo.news', w: 2, h: 2, variant: 'stat' });
		expect(added.options).toEqual({
			label: 'Daily',
			feeds: ['https://b.lan/rss'],
			count: 8,
			mode: 'new'
		});
		expect(Object.keys(added.options)).toEqual(['label', 'feeds', 'count', 'mode']);
	});

	test('card types without stat offer no style; existing cards reopen with their options', async ({
		page
	}) => {
		const m = await mock(page);
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), 'Weather');
		const weather = page.getByRole('dialog', { name: 'New card: Weather' });
		await expect(weather.getByLabel('Place')).toBeVisible();
		await expect(weather.getByLabel('Style')).toHaveCount(0);
		await weather.getByRole('button', { name: 'Cancel' }).click();

		const faces = page.getByTestId('integration-face');
		await expect(faces).toHaveText(['News', 'Weather', 'News', 'gone', 'News']);
		await faces.first().click();
		const edit = page.getByRole('dialog', { name: 'Edit card: News' });
		await expect(edit.getByLabel('Title')).toHaveValue('Tech');
		await expect(
			edit.getByRole('group', { name: 'Feeds' }).getByLabel('Item 1', { exact: true })
		).toHaveValue('https://a.lan/feed');
		await edit.getByLabel('Title').fill('Tech 2');
		await edit.getByRole('button', { name: 'Apply' }).click();
		await save(page);
		const saved = m.puts.at(-1) as SavedDoc;
		expect(saved.boards[0].sections[0].cards[1].options).toEqual({ ...news, label: 'Tech 2' });
	});

	test('the preview of a saved card shows its last value with the options being edited (M22j AC4)', async ({
		page
	}) => {
		await mock(page);
		await startEditing(page);
		await page.getByTestId('integration-face').first().click();
		const edit = page.getByRole('dialog', { name: 'Edit card: News' });
		const preview = edit.getByRole('group', { name: 'Preview' });
		await expect(preview).toContainText('No link here');
		await expect(preview).not.toContainText('Preview after saving');
		// One row tall, the card shows only the first item: the draft's size is previewed.
		await setSize(edit, { h: 1 });
		await expect(preview).not.toContainText('No link here');
		await expect(preview).toContainText('Bold');
		// The style of the form changes it too.
		await expect(preview.locator('.cell')).toHaveAttribute('data-variant', 'compact');
		await edit.getByLabel('Style').selectOption('stat');
		await expect(preview.locator('.cell')).toHaveAttribute('data-variant', 'stat');
	});

	test('the preview of a new card is its picture with a note (M22j AC4)', async ({ page }) => {
		await mock(page);
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), 'News');
		const dlg = page.getByRole('dialog', { name: 'New card: News' });
		await expect(dlg.getByRole('group', { name: 'Preview' })).toContainText('Preview after saving');
	});
});

test('card labels follow the locale with an English fallback', async ({ browser }) => {
	const context = await browser.newContext({ locale: 'es-ES' });
	const page = await context.newPage();
	await mock(page);
	await page.goto('/');
	await expect(page.locator('[data-view="list"]').first().getByRole('heading')).toHaveText(
		'Noticias'
	);
	await expect(
		page.locator('[data-view="forecast"]').getByRole('img', { name: 'Lluvia' })
	).toBeVisible();
	await context.close();
});

test('a failing values request shows an error instead of loading forever', async ({ page }) => {
	await mock(page);
	// Registered last, so it wins over the mock's values route.
	await page.route('**/api/values*', (route) => route.fulfill({ status: 500, body: '' }));
	await page.goto('/');
	await expect(page.getByTestId('integration-error')).toHaveCount(4);
	await expect(page.getByTestId('integration-loading')).toHaveCount(0);
	await expect(page.getByTestId('integration-error').first()).toHaveText(
		'Something went wrong getting the data'
	);
	await expect(page.locator('.section[data-layout="list"]')).toContainText('News');
});

test.describe('plugin cards', () => {
	// Cards of plugins that are not installed, failed to load, or refuse their
	// options (ADR 0021): the server answers why it shows no value.
	const absentOptions = { url: 'https://a.lan', n: Array.from({ length: 30 }, (_, i) => i) };
	function pluginDoc() {
		const doc: { boards: { sections: { cards: unknown[] }[] }[] } = makeDoc();
		doc.boards[0].sections[0].cards = [
			{ id: 'cAbsent', type: 'rss.feed', w: 1, h: 1, options: absentOptions },
			{ id: 'cBroken', type: 'broken.card', w: 1, h: 1, options: {} },
			{ id: 'cBad', type: 'demo.news', w: 1, h: 1, options: news }
		];
		return doc;
	}
	const fail = (code: string) => ({
		value: null,
		fetchedAt: null,
		stale: false,
		error: { code, at }
	});
	const pluginValues = {
		cAbsent: fail('not_installed'),
		cBroken: fail('plugin_error'),
		cBad: fail('invalid_options'),
		cRow: listValue([{ title: 'First story' }])
	};

	test('show why they have no value, in both languages', async ({ browser }) => {
		for (const [locale, texts] of [
			[
				'en-US',
				[
					'Plugin “rss” is not installed',
					'Plugin “broken” failed to load',
					'The plugin does not accept these options. Edit this card'
				]
			],
			[
				'es-ES',
				[
					'El plugin «rss» no está instalado',
					'El plugin «broken» no se pudo cargar',
					'El plugin no acepta estas opciones. Edita esta tarjeta'
				]
			]
		] as const) {
			const context = await browser.newContext({ locale });
			const page = await context.newPage();
			const m = await mock(page, { doc: pluginDoc(), values: pluginValues });
			await page.goto('/');
			const grid = page.locator('.section[data-layout="grid"]');
			await expect(grid.getByTestId('integration-error')).toHaveText([...texts]);
			await expect(grid.getByTestId('integration').nth(0)).toContainText('rss.feed');
			await expect(grid.getByTestId('integration').nth(1)).toContainText('broken.card');
			const url = new URL(m.valueCalls[0]);
			expect(url.searchParams.get('cards')?.split(',').sort()).toEqual([
				'cAbsent',
				'cBad',
				'cBroken',
				'cRow'
			]);
			await context.close();
		}
	});

	test('until the catalog loads, plugin cards wait instead of saying "not installed"', async ({
		page
	}) => {
		const m = await mock(page, { doc: pluginDoc(), values: pluginValues });
		let release!: () => void;
		const gate = new Promise<void>((r) => (release = r));
		// Registered last, so it wins over the mock's catalog route.
		await page.route('**/api/integrations', async (route) => {
			await gate;
			await route.fulfill({ json: catalog });
		});
		await page.goto('/');
		const absent = page.locator('.cell[data-type="rss.feed"]');
		await expect(absent.getByTestId('integration-loading')).toBeVisible();
		await page.waitForTimeout(300);
		expect(m.valueCalls).toHaveLength(0);
		release();
		await expect(absent.getByTestId('integration-error')).toHaveText(
			'Plugin “rss” is not installed'
		);
	});

	for (const width of [1440, 375]) {
		test(`a 1×1 card fits its message, and its edit face its type (${width}px)`, async ({
			page
		}) => {
			await page.setViewportSize({ width, height: 900 });
			const doc = pluginDoc();
			doc.boards[0].sections[0].cards[0] = {
				id: 'cAbsent',
				type: 'acme-long-plugin-name.some-card',
				w: 1,
				h: 1,
				options: {}
			};
			doc.boards[0].sections[0].cards.push({
				id: 'cOdd',
				type: 'some_unknown_type_with_a_long_name',
				w: 1,
				h: 1,
				options: {}
			});
			await mock(page, { doc, values: pluginValues });
			await page.goto('/');
			const cell = page.locator('.cell[data-type="acme-long-plugin-name.some-card"]');
			const error = cell.getByTestId('integration-error');
			const full = 'Plugin “acme-long-plugin-name” is not installed';
			await expect(error).toHaveText(full);
			await expect(error).toHaveAttribute('title', full);
			const inside = async (inner: typeof error, outer: typeof error) => {
				const a = (await inner.boundingBox())!;
				const b = (await outer.boundingBox())!;
				expect(a.y + a.height).toBeLessThanOrEqual(b.y + b.height + 0.5);
				expect(a.x + a.width).toBeLessThanOrEqual(b.x + b.width + 0.5);
			};
			await inside(error, cell);
			// The text is clipped by lines, not cut in the middle of one.
			const clipped = await error.evaluate((el) => el.scrollHeight > el.clientHeight + 1);
			if (clipped) await expect(error).toHaveCSS('-webkit-line-clamp', /\d/);
			const odd = page.locator('.cell[data-type="some_unknown_type_with_a_long_name"]');
			const unsupported = odd.locator('.unsupported');
			await expect(unsupported).toHaveAttribute(
				'title',
				'Unsupported card type: some_unknown_type_with_a_long_name'
			);
			await expect(unsupported).toHaveCSS('-webkit-line-clamp', /\d/);
			await inside(unsupported, odd);

			await page.getByRole('button', { name: 'Edit', exact: true }).click();
			const face = page
				.locator('[data-type="acme-long-plugin-name.some-card"]')
				.getByTestId('integration-face');
			await expect(face).toHaveCSS('text-overflow', 'ellipsis');
			await expect(face).toHaveAttribute('title', 'acme-long-plugin-name.some-card');
			const handle = page.getByRole('button', { name: 'Move cAbsent' });
			const f = (await face.boundingBox())!;
			const h = (await handle.boundingBox())!;
			// Clear of the handle's corner: beside it, or (a narrow cell) below it.
			expect(f.x >= h.x + h.width - 0.5 || f.y >= h.y + h.height - 0.5).toBe(true);
			await inside(face, page.locator('[data-type="acme-long-plugin-name.some-card"] .face'));
		});
	}

	test('a card without its plugin shows its options read-only, moves and deletes', async ({
		page
	}) => {
		const m = await mock(page, { doc: pluginDoc(), values: pluginValues });
		await startEditing(page);
		const faces = page.getByTestId('integration-face');
		await expect(faces).toHaveText(['rss.feed', 'broken.card', 'News', 'News']);

		await faces.first().click();
		const dlg = page.getByRole('dialog', { name: 'Edit card: rss.feed' });
		await expect(dlg.getByTestId('plugin-missing')).toHaveText(
			'This card’s type “rss.feed” is not available. Its options are kept and shown below; you can move or delete the card.'
		);
		const json = dlg.getByLabel('Options');
		await expect(json).toHaveJSProperty('readOnly', true);
		expect(JSON.parse(await json.inputValue())).toEqual(absentOptions);
		// Long options start at the top, caret included.
		await json.focus();
		await expect(json).toHaveJSProperty('scrollTop', 0);
		await expect(json).toHaveJSProperty('selectionStart', 0);
		await expect(dlg.getByRole('textbox')).toHaveCount(1);
		// Read-only: nothing to apply.
		await expect(dlg.getByRole('button', { name: 'Apply' })).toHaveCount(0);
		await dlg.getByRole('button', { name: 'Close' }).click();
		await expect(dlg).toHaveCount(0);

		// Move it after the broken card with the keyboard.
		await page.getByRole('button', { name: 'Move cAbsent' }).focus();
		await page.keyboard.press('Space');
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('Space');
		await expect(faces).toHaveText(['broken.card', 'rss.feed', 'News', 'News']);

		page.once('dialog', (d) => void d.accept());
		await faces.nth(1).click();
		await page
			.getByRole('dialog', { name: 'Edit card: rss.feed' })
			.getByRole('button', { name: 'Delete card' })
			.click();
		await expect(faces).toHaveText(['broken.card', 'News', 'News']);
		await save(page);
		const saved = m.puts.at(-1) as SavedDoc;
		expect(saved.boards[0].sections[0].cards.map((c) => c.id)).toEqual(['cBroken', 'cBad']);
	});
});
