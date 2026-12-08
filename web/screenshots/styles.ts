import { expect, SCHEMA_VERSION, seed, test } from '../e2e/helpers';
import { DESKTOP, guard, idle, json, NOW, settled, shootElement } from './lib';

// The card style gallery (M10b, docs/user/cards.md): one image per style in
// docs/images/styles/<name>.png, showing one section drawn from canned data in
// fixtures/styles.json. Same rules as cards.ts: the board is seeded through
// the real API and every upstream answer is canned.

interface StyleCard {
	id: string;
	type: string;
	variant?: string;
	w: number;
	h: number;
	options: Record<string, unknown>;
	result?: Record<string, unknown>;
	status?: Record<string, unknown>;
}

interface StyleFixture {
	title: string;
	layout?: string;
	cards: StyleCard[];
}

const fixtures = json<Record<string, StyleFixture>>('styles.json');

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	reducedMotion: 'reduce',
	viewport: DESKTOP,
	deviceScaleFactor: 1
});

for (const [name, fixture] of Object.entries(fixtures)) {
	test(`${name}.png`, async ({ page, context, request, baseURL }) => {
		const origin = new URL(baseURL!).origin;
		const byId = <T>(pick: (c: StyleCard) => T | undefined) =>
			Object.fromEntries(
				fixture.cards.flatMap((c) => (pick(c) === undefined ? [] : [[c.id, pick(c)]]))
			) as Record<string, never>;
		const blocked = await guard(context, origin, {
			values: byId((c) => c.result),
			status: byId((c) => c.status)
		});
		await page.clock.setFixedTime(NOW);

		const doc = {
			version: SCHEMA_VERSION,
			connections: [],
			boards: [
				{
					id: 'bShot',
					slug: 'home',
					title: 'Styles',
					sections: [
						{
							id: 'sShot',
							title: fixture.title,
							span: 1,
							layout: fixture.layout,
							cards: fixture.cards.map(({ id, type, variant, w, h, options }) => ({
								id,
								type,
								variant,
								w,
								h,
								options
							}))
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

		await page.goto('/');
		const section = page.getByTestId('section');
		await expect(section).toBeVisible();
		await expect(page.getByTestId('card')).toHaveCount(fixture.cards.length);
		if (fixture.cards.some((c) => c.type !== 'link')) {
			await settled(page);
		} else {
			await expect(page.locator('[data-testid="status"].up')).toHaveCount(fixture.cards.length);
			await idle(page);
		}
		await shootElement(page, section, `styles/${name}.png`);
		expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
	});
}
