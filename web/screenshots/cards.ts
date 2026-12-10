import type { Manifest } from '../src/lib/api/integrations';
import { expect, SCHEMA_VERSION, seed, test } from '../e2e/helpers';
import { DESKTOP, guard, idle, json, NOW, settled, shootElement } from './lib';

// The card gallery (M10a, docs/user/cards.md): one image per card type in
// docs/images/cards/<type>.png, showing only that card with canned values from
// fixtures/cards.json. Same rules as shots.ts: the board is seeded through the
// real API, every upstream answer is canned, and any request that would leave
// the server's origin or reach an upstream route fails the test.

interface CardFixture {
	/** Rows tall (default: the card type's own default height). */
	h?: number;
	/** Grid columns wide (default 4: one board column); the section widens to fit. */
	w?: number;
	options: Record<string, unknown>;
	/**
	 * Integrations whose connection the card names through its own fields
	 * (ADR 0060): one connection is seeded for each, with the id of the
	 * integration.
	 */
	connections?: string[];
	/** Extra options of the card type's own connection (a required field besides the address). */
	connectionOptions?: Record<string, unknown>;
	/** What /api/values answers for the card (see values.json). */
	result?: Record<string, unknown>;
	/** What /api/status answers for a link card. */
	status?: Record<string, unknown>;
}

const fixtures = json<Record<string, CardFixture>>('cards.json');
/** The id of the card under test: the only card of the board. */
const ID = 'shot';

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	reducedMotion: 'reduce',
	viewport: DESKTOP,
	deviceScaleFactor: 1
});

// AC2: a card type of the server that has no fixture fails here, so a new
// card cannot be added without its picture.
test('every card type has a fixture', async ({ request }) => {
	const res = await request.get('/api/integrations');
	const { integrations } = (await res.json()) as { integrations: Manifest[] };
	// The host card types (ADR 0058) are not in the catalog; the Go docs test
	// (internal/docscheck) keeps this list honest through config.HostCardTypes.
	const types = integrations
		.flatMap((m) => m.cards.map((c) => c.type))
		.concat('link', 'clock', 'countdown', 'embed', 'note', 'bookmarks', 'search');
	expect(types.filter((t) => !Object.hasOwn(fixtures, t))).toEqual([]);
	expect(Object.keys(fixtures).filter((t) => !types.includes(t))).toEqual([]);
});

for (const [type, fixture] of Object.entries(fixtures)) {
	test(`${type}.png`, async ({ page, context, request, baseURL }) => {
		const origin = new URL(baseURL!).origin;
		const blocked = await guard(context, origin, {
			values: fixture.result ? { [ID]: fixture.result } : {},
			status: fixture.status ? { [ID]: fixture.status } : {}
		});
		await page.clock.setFixedTime(NOW);

		const catalog = (await (await request.get('/api/integrations')).json()) as {
			integrations: Manifest[];
		};
		const manifest = catalog.integrations.find((m) => type.startsWith(`${m.id}.`));
		const spec = manifest?.cards.find((c) => c.type === type);
		const urlField = manifest?.connection?.urlField;
		const named = (fixture.connections ?? []).map((id) => {
			const field = catalog.integrations.find((m) => m.id === id)?.connection?.urlField;
			return {
				id,
				integration: id,
				name: id,
				options: field ? { [field]: `http://${id}.home.lan:8080` } : {}
			};
		});
		const doc = {
			version: SCHEMA_VERSION,
			connections: [
				...(manifest?.connection
					? [
							{
								id: 'conn',
								integration: manifest.id,
								name: manifest.id,
								options: {
									...(urlField ? { [urlField]: 'http://server.home.lan:8080' } : {}),
									...fixture.connectionOptions
								}
							}
						]
					: []),
				...named
			],
			boards: [
				{
					id: 'bShot',
					slug: 'home',
					title: 'Cards',
					sections: [
						{
							id: 'sShot',
							title: 'Card',
							span: Math.ceil((fixture.w ?? 4) / 4),
							cards: [
								{
									id: ID,
									type,
									w: fixture.w ?? 4,
									h: fixture.h ?? spec?.h ?? 2,
									options: fixture.options
								}
							]
						}
					]
				}
			]
		};
		await seed(
			request,
			JSON.stringify(doc, (k, v: unknown) =>
				typeof v === 'string' && v.startsWith('ICON:')
					? `${origin}/shots-icons/${v.slice(5)}.svg`
					: v
			)
		);

		if (type === 'embed') {
			// The framed site is a canned page; the guard blocks every real one.
			await context.route('http://status.home.lan/**', (route) =>
				route.fulfill({
					contentType: 'text/html',
					body: `<!doctype html><meta charset="utf-8"><body style="margin:0;font:16px system-ui;background:#f4f7f5;color:#1d2b24"><div style="padding:16px"><h2 style="margin:0 0 12px">Status</h2><p style="margin:6px 0">&#9679; Web <b style="color:#1a7f4b">operational</b></p><p style="margin:6px 0">&#9679; Database <b style="color:#1a7f4b">operational</b></p><p style="margin:6px 0">&#9679; Backups <b style="color:#1a7f4b">operational</b></p></div></body>`
				})
			);
		}
		await page.goto('/');
		const card = page.getByTestId('card');
		await expect(card).toBeVisible();
		if (type === 'link') {
			await expect(page.locator('[data-testid="status"].up')).toBeVisible();
			await expect(card.locator('img')).toHaveCount(1);
			await idle(page);
		} else if (type === 'clock') {
			// Host cards have no value to wait for (ADR 0058).
			await expect(page.getByTestId('clock-time')).toHaveText('11:00');
			await idle(page);
		} else if (type === 'countdown') {
			await expect(page.getByTestId('countdown-value')).toBeVisible();
			await idle(page);
		} else if (type === 'embed') {
			await expect(
				page.frameLocator('[data-testid="embed"] iframe').getByText('Backups')
			).toBeVisible();
			await idle(page);
		} else if (type === 'note') {
			await expect(page.getByTestId('note-text')).toBeVisible();
			await idle(page);
		} else if (type === 'bookmarks') {
			await expect(page.getByTestId('bookmarks').getByRole('link')).toHaveCount(5);
			await expect(card.locator('img')).toHaveCount(3);
			await idle(page);
		} else if (type === 'search') {
			await expect(page.getByTestId('search-input')).toBeVisible();
			await idle(page);
		} else {
			await settled(page);
			// News thumbnails come from the fixtures' image host (M13d1).
			if (type === 'news.feed') await expect(card.locator('img')).toHaveCount(3);
		}
		await shootElement(page, card, `cards/${type}.png`);
		expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
	});
}
