import type { Locator, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, test } from './helpers';

// M12d: the `gauge` and `chart` views (ADR 0059). The catalog, config, session
// and values are answered here (page.route): no integration, no network.

const manifest = {
	id: 'demo',
	version: '1.0.0',
	contract: 1,
	cards: ['gauge', 'chart'].map((view) => ({
		type: `demo.${view}`,
		labelKey: `card.${view}`,
		view,
		stat: false,
		ttlSec: 30,
		w: 2,
		h: 2,
		fields: []
	})),
	i18n: {
		en: { 'card.gauge': 'Server load', 'card.chart': 'Room climate', memory: 'Memory' },
		es: { 'card.gauge': 'Carga del servidor', 'card.chart': 'Clima de la sala', memory: 'Memoria' }
	}
};

const card = (id: string, type: string, h = 2) => ({ id, type, w: 2, h, options: {} });

const doc = {
	version: SCHEMA_VERSION,
	boards: [
		{
			id: 'bHome',
			slug: 'home',
			title: 'Home',
			sections: [
				{
					id: 's1',
					title: 'Cards',
					span: 2,
					cards: [
						card('cGauge', 'demo.gauge'),
						card('cChart', 'demo.chart'),
						card('cEmptyGauge', 'demo.gauge'),
						card('cNoNumbers', 'demo.chart')
					]
				},
				{
					id: 's2',
					title: 'Rows',
					span: 2,
					layout: 'list',
					cards: [card('rGauge', 'demo.gauge', 1), card('rChart', 'demo.chart', 1)]
				},
				{
					id: 's3',
					title: 'Blank',
					span: 2,
					layout: 'list',
					cards: [card('rNoSeries', 'demo.chart', 1)]
				}
			]
		}
	]
};

const value = (data: unknown) => ({
	value: { data },
	fetchedAt: new Date().toISOString(),
	stale: false,
	error: null
});

/** A reading every 10 minutes for two hours, ending now. */
function readings() {
	const end = Math.floor(Date.now() / 1000) * 1000 - 30_000;
	const values = [18, 18.5, 19, 20.25, 21, 22.5, 21.5, null, null, 20, 19.5, 21, 21.9];
	return values.map((v, i) => ({
		t: new Date(end - (values.length - 1 - i) * 600_000).toISOString().replace('.000Z', 'Z'),
		v
	}));
}

const gaugeData = {
	items: [
		{ label: 'CPU', percent: 37 },
		{ labelKey: 'memory', percent: 82, value: 13.1, unit: 'GB', level: 'warning' },
		{ label: 'Disk', percent: 97, level: 'error' },
		{ label: 'Big', percent: 50, value: 1234567, unit: 'B' }
	]
};
const chartData = () => ({
	series: [
		{ label: 'Living room', unit: '°C', points: readings() },
		{
			label: 'Humidity',
			unit: '%',
			min: 0,
			max: 100,
			points: readings().map((p) => ({ ...p, v: p.v === null ? null : p.v * 2 }))
		}
	]
});

async function mock(page: Page) {
	await page.route('**/api/auth/session', (route) =>
		route.fulfill({
			json: { enabled: false, guestView: false, user: { name: 'ana', source: 'proxy' } }
		})
	);
	await page.route('**/api/config', (route) =>
		route.fulfill({ json: doc, headers: { ETag: '"1"' } })
	);
	await page.route('**/api/integrations', (route) =>
		route.fulfill({ json: { contract: 1, integrations: [manifest] } })
	);
	await page.route('**/api/values*', (route) =>
		route.fulfill({
			json: {
				cGauge: value(gaugeData),
				cChart: value(chartData()),
				cEmptyGauge: value({ items: [] }),
				cNoNumbers: value({ series: [{ label: 'Pressure', unit: 'hPa', points: [] }] }),
				rGauge: value(gaugeData),
				rChart: value(chartData()),
				rNoSeries: value({ series: [{ label: 'Pressure', unit: 'hPa', points: [] }] })
			}
		})
	);
}

const strokeOf = (l: Locator) => l.evaluate((el) => getComputedStyle(el).stroke);

for (const [locale, t] of [
	[
		'en-US',
		{
			empty: 'Nothing to show yet',
			memory: 'Memory',
			warn: /^13\.1\s+GB, Warning$/,
			err: /^97%, Error$/,
			pct: /^37%$/,
			big: /^1\.2M\s+B$/,
			last: /^21\.9\s+°C$/,
			summary: /^Latest 21\.9\s+°C, lowest 18\s+°C, highest 22\.5\s+°C, since 2 hours ago$/
		}
	],
	[
		'es-ES',
		{
			empty: 'Aún no hay nada que mostrar',
			memory: 'Memoria',
			warn: /^13,1\s+GB, Aviso$/,
			err: /^97\s%, Error$/,
			pct: /^37\s%$/,
			big: /^1,2\s+M\s+B$/,
			last: /^21,9\s+°C$/,
			summary: /^Último 21,9\s+°C, mínimo 18\s+°C, máximo 22,5\s+°C, desde hace 2 horas$/
		}
	]
] as const) {
	test.describe(`gauge and chart in ${locale}`, () => {
		test.use({ locale, viewport: { width: 1280, height: 1000 } });

		test('a one-row chart card draws a trend line; one without a series draws none', async ({
			page
		}) => {
			await mock(page);
			await page.goto('/');
			const row = (id: string) => page.locator(`[data-card-id="${id}"]`);
			await expect(row('rChart').getByTestId('sparkline')).toHaveCount(1);
			await expect(row('rChart').getByTestId('sparkline').locator('path')).toHaveAttribute(
				'd',
				/^M/
			);
			await expect(row('rNoSeries')).toBeVisible();
			await expect(row('rNoSeries').getByTestId('sparkline')).toHaveCount(0);
			// The full chart card keeps its own chart, no trend line.
			await expect(row('cChart').getByTestId('sparkline')).toHaveCount(0);
		});

		test('a gauge card shows meters with their attributes and translated text', async ({
			page
		}) => {
			await mock(page);
			await page.goto('/');
			const meters = page.getByRole('meter');
			// The four meters of the full card; the one-row cell and the empty
			// card draw none.
			await expect(meters).toHaveCount(4);
			const cpu = page.getByRole('meter', { name: 'CPU' });
			await expect(cpu).toHaveAttribute('aria-valuemin', '0');
			await expect(cpu).toHaveAttribute('aria-valuemax', '100');
			await expect(cpu).toHaveAttribute('aria-valuenow', '37');
			await expect(cpu).toHaveAttribute('aria-valuetext', t.pct);
			await expect(cpu).toHaveAccessibleName('CPU');

			const memory = page.getByRole('meter', { name: t.memory });
			await expect(memory).toHaveAttribute('aria-valuenow', '82');
			await expect(memory).toHaveAttribute('aria-valuetext', t.warn);
			await expect(memory.locator('.middle')).toHaveText(/13[.,]1\s+GB/);

			const disk = page.getByRole('meter', { name: 'Disk' });
			await expect(disk).toHaveAttribute('aria-valuetext', t.err);
			await expect(page.getByRole('meter', { name: 'Big' })).toHaveAttribute(
				'aria-valuetext',
				t.big
			);
		});

		test('an empty gauge shows the empty state', async ({ page }) => {
			await mock(page);
			await page.goto('/');
			const empty = page.getByTestId('integration').filter({ hasText: t.empty });
			await expect(empty.first()).toBeVisible();
			await expect(empty.first().getByRole('meter')).toHaveCount(0);
		});

		test('a chart card shows a line, the last value and a hidden summary', async ({ page }) => {
			await mock(page);
			await page.goto('/');
			const series = page.getByTestId('chart-series');
			await expect(series.first()).toBeVisible();
			const room = series.filter({ hasText: 'Living room' }).first();
			await expect(room.getByTestId('chart-last')).toHaveText(t.last);
			// The line is hidden from assistive technology and broken at the hole.
			const line = room.getByTestId('chart-line');
			await expect(line).toHaveAttribute('aria-hidden', 'true');
			const d = await line.locator('path').evaluateAll((ps) => ps.map((p) => p.getAttribute('d')));
			expect(d).toHaveLength(2);
			for (const p of d) expect(p).toMatch(/^M[\d.]+ [\d.]+(L[\d.]+ [\d.]+)+$/);
			await expect(room.getByTestId('chart-summary')).toHaveText(t.summary);
			// A line without readings shows a dash and no drawing.
			const none = series.filter({ hasText: 'Pressure' });
			await expect(none.getByTestId('chart-last')).toHaveText('—');
			await expect(none.getByTestId('chart-line')).toHaveCount(0);
		});

		test('both cards are one row in a list section', async ({ page }) => {
			await mock(page);
			await page.goto('/');
			const rows = page
				.getByTestId('section')
				.filter({ hasText: 'Rows' })
				.getByTestId('integration');
			await expect(rows).toHaveCount(2);
			await expect(rows.nth(0)).toContainText('CPU');
			await expect(rows.nth(0)).toContainText(/37\s?%/);
			await expect(rows.nth(1)).toContainText('Living room');
			await expect(rows.nth(1)).toContainText(/21[.,]9\s+°C/);
			await expect(rows.nth(0).getByRole('meter')).toHaveCount(0);
			await expect(rows.nth(1).getByTestId('chart-line')).toHaveCount(0);
		});
	});
}

test.describe('themes', () => {
	test.use({ locale: 'en-US', viewport: { width: 1280, height: 1000 } });

	test('the ring and the line follow the theme and the level', async ({ page }) => {
		await mock(page);
		const strokes: Record<string, string[]> = {};
		for (const scheme of ['light', 'dark'] as const) {
			await page.emulateMedia({ colorScheme: scheme });
			await page.goto('/');
			await expect(page.getByRole('meter').first()).toBeVisible();
			const fill = (name: string) => page.getByRole('meter', { name }).locator('.fill');
			const track = page.getByRole('meter', { name: 'CPU' }).locator('.track');
			strokes[scheme] = [
				await strokeOf(fill('CPU')),
				await strokeOf(fill('Memory')),
				await strokeOf(fill('Disk')),
				await strokeOf(track),
				await strokeOf(page.getByTestId('chart-line').first().locator('path').first())
			];
			// The level changes the colour: normal, warning and error differ.
			expect(new Set(strokes[scheme].slice(0, 3)).size).toBe(3);
			// Nothing is invisible or left to the browser's default.
			for (const s of strokes[scheme]) expect(s).not.toBe('none');
		}
		// Theme tokens differ between light and dark (the accent and the track).
		expect(strokes.light[0]).not.toBe(strokes.dark[0]);
		expect(strokes.light[3]).not.toBe(strokes.dark[3]);
	});
});
