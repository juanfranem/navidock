import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, seed, test } from '../e2e/helpers';
import { DESKTOP, guard, json, NOW, settled, shoot } from './lib';

// The example dashboards (M10d, docs/user/examples.md): one image per file of
// examples/dashboards in docs/images/examples/<name>.png. The file itself is
// seeded, as after importing it; every card gets the canned answer of its type
// from fixtures/cards.json. Same rules as shots.ts: any request that would
// leave the server's origin or reach an upstream route fails the test.

interface CardFixture {
	result?: Record<string, unknown>;
	status?: Record<string, unknown>;
}

interface Example {
	boards: { sections: { cards: { id: string; type: string }[] }[] }[];
}

const DIR = path.join(import.meta.dirname, '../../examples/dashboards');
const fixtures = json<Record<string, CardFixture>>('cards.json');

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	reducedMotion: 'reduce',
	viewport: DESKTOP,
	deviceScaleFactor: 1
});

for (const file of readdirSync(DIR)
	.filter((f) => f.endsWith('.json'))
	.sort()) {
	const name = path.basename(file, '.json');

	test(`examples/${name}.png`, async ({ page, context, request }, info) => {
		const raw = readFileSync(path.join(DIR, file), 'utf8');
		const cards = (JSON.parse(raw) as Example).boards.flatMap((b) =>
			b.sections.flatMap((s) => s.cards)
		);
		const missing = cards.filter((c) => !Object.hasOwn(fixtures, c.type)).map((c) => c.type);
		expect(missing, 'card types without a fixture in fixtures/cards.json').toEqual([]);

		const values: Record<string, Record<string, unknown>> = {};
		const status: Record<string, Record<string, unknown>> = {};
		for (const c of cards) {
			const f = fixtures[c.type];
			if (f.result) values[c.id] = f.result;
			if (f.status) status[c.id] = f.status;
		}
		const origin = new URL(info.project.use.baseURL!).origin;
		const blocked = await guard(context, origin, { values, status });
		await page.clock.setFixedTime(NOW);
		await seed(request, raw);

		await page.goto('/');
		await settled(page);
		await shoot(page, `examples/${name}.png`, true);
		expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
	});
}
