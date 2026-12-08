import { readdirSync } from 'node:fs';
import path from 'node:path';
import type { Manifest } from '../src/lib/api/integrations';
import { expect, SCHEMA_VERSION, seed, test } from '../e2e/helpers';
import { DESKTOP, guard, json, NOW, settled, shootElement } from './lib';

// The view gallery (M10b, docs/plugins/views.md): one image per view a plugin
// may use, in docs/images/views/<view>.png. Each is a plugin-shaped card whose
// value is the file fixtures/views/<view>.json, the same JSON the page shows.
// The card's manifest is added to the real /api/integrations answer; every
// upstream answer is canned and any other outside request fails the test.

const DIR = path.join(import.meta.dirname, 'fixtures', 'views');
const views = readdirSync(DIR)
	.filter((f) => f.endsWith('.json'))
	.map((f) => f.slice(0, -'.json'.length))
	.sort();
const ID = 'shot';
/** Rows tall per view, so each picture is as tall as its content (default 4). */
const HEIGHT: Record<string, number> = { counts: 2, forecast: 2, list: 3, chart: 2 };

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	reducedMotion: 'reduce',
	viewport: DESKTOP,
	deviceScaleFactor: 1
});

for (const view of views) {
	test(`${view}.png`, async ({ page, context, request, baseURL }) => {
		const origin = new URL(baseURL!).origin;
		const type = `demo.${view}`;
		const value = json<Record<string, unknown>>(`views/${view}.json`);
		const blocked = await guard(context, origin, { values: { [ID]: { value } }, status: {} });
		await page.clock.setFixedTime(NOW);

		const demo = {
			id: 'demo',
			version: '1.0.0',
			contract: 1,
			cards: [
				{
					type,
					labelKey: 'card',
					fields: [],
					view,
					stat: false,
					ttlSec: 600,
					w: 4,
					h: HEIGHT[view] ?? 4
				}
			],
			i18n: { en: { card: `Plugin view: ${view}` } }
		};
		await context.route(
			(url) => url.origin === origin && url.pathname === '/api/integrations',
			async (route) => {
				const res = await route.fetch();
				const body = (await res.json()) as { integrations: Manifest[] };
				await route.fulfill({
					response: res,
					json: { ...body, integrations: [...body.integrations, demo] }
				});
			}
		);

		const doc = {
			version: SCHEMA_VERSION,
			connections: [],
			boards: [
				{
					id: 'bShot',
					slug: 'home',
					title: 'Views',
					sections: [
						{
							id: 'sShot',
							title: 'View',
							span: 1,
							cards: [{ id: ID, type, w: 4, h: HEIGHT[view] ?? 4, options: {} }]
						}
					]
				}
			]
		};
		await seed(request, JSON.stringify(doc));

		await page.goto('/');
		const card = page.getByTestId('card');
		await expect(card).toBeVisible();
		await settled(page);
		await shootElement(page, card, `views/${view}.png`);
		expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
	});
}
