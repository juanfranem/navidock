import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { chartSummary, formatChartValue, readChart, sparkPath, type ChartPoint } from './chart.js';

interface Case {
	name: string;
	keys?: string[];
	data: unknown;
	want: unknown;
	ts?: unknown;
}

// The same file the Go tests run (internal/integration/gauge_chart_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/chart-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared chart cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(20);
	});

	for (const c of cases) {
		it(c.name, () => {
			const keys = c.keys ?? [];
			const got = readChart(c.data, (k) => keys.includes(k));
			expect(got).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	const at = (i: number) =>
		new Date(Date.UTC(2026, 11, 8, 0, i)).toISOString().replace('.000Z', 'Z');

	it('keeps the newest 150 points', () => {
		const points = Array.from({ length: 160 }, (_, i) => ({ t: at(i), v: i }));
		const p = readChart({ series: [{ points }] }, () => false)!.series[0].points;
		expect(p).toHaveLength(150);
		expect([p[0].v, p[149].v]).toEqual([10, 159]);
	});

	it('drops a hole that becomes the first point after the cut', () => {
		const points = [
			{ t: at(0), v: 1 },
			...Array.from({ length: 150 }, (_, i) => ({ t: at(i + 1), v: null })),
			{ t: at(151), v: 2 }
		];
		const p = readChart({ series: [{ points }] }, () => false)!.series[0].points;
		expect(p).toEqual([{ t: at(151), v: 2 }]);
	});

	it('rejects times that are not RFC 3339', () => {
		const times = [
			'2026-12-08T24:00:00Z',
			'2026-02-31T10:00:00Z',
			'2026-12-08t09:00:00z',
			'2026-12-08'
		];
		for (const t of times) {
			const got = readChart({ series: [{ points: [{ t, v: 1 }] }] }, () => false);
			expect(got, t).toEqual({ series: [{ points: [] }] });
		}
	});
});

const pt = (i: number, v: number | null): ChartPoint => ({
	t: new Date(Date.UTC(2026, 11, 8, 9, i * 10)).toISOString().replace('.000Z', 'Z'),
	v
});

describe('sparkPath', () => {
	it('scales time to x and the data range to y (up is larger)', () => {
		expect(sparkPath([pt(0, 0), pt(1, 5), pt(2, 10)], undefined, undefined, 100, 20)).toEqual([
			'M0 20L50 10L100 0'
		]);
	});

	it('uses the fixed scale and clamps values outside it', () => {
		expect(sparkPath([pt(0, -5), pt(1, 50), pt(2, 200)], 0, 100, 100, 10)).toEqual([
			'M0 10L50 5L100 0'
		]);
	});

	it('spaces points by time, not by index', () => {
		const pts = [pt(0, 0), pt(1, 1), pt(4, 2)];
		expect(sparkPath(pts, 0, 2, 100, 10)).toEqual(['M0 10L25 5L100 0']);
	});

	it('draws a flat series at mid-height', () => {
		expect(sparkPath([pt(0, 7), pt(1, 7)], undefined, undefined, 100, 20)).toEqual([
			'M0 10L100 10'
		]);
	});

	it('breaks at a hole', () => {
		expect(
			sparkPath(
				[pt(0, 0), pt(1, 10), pt(2, null), pt(3, 0), pt(4, 10)],
				undefined,
				undefined,
				80,
				10
			)
		).toEqual(['M0 10L20 0', 'M60 10L80 0']);
	});

	it('draws a point alone between holes as a dot', () => {
		expect(
			sparkPath([pt(0, 0), pt(1, null), pt(2, 5), pt(3, null), pt(4, 10)], 0, 10, 40, 10)
		).toEqual(['M0 10h0', 'M20 5h0', 'M40 0h0']);
	});

	it('has no line with fewer than two numbers', () => {
		expect(sparkPath([], undefined, undefined, 100, 10)).toEqual([]);
		expect(sparkPath([pt(0, 3)], undefined, undefined, 100, 10)).toEqual([]);
		expect(sparkPath([pt(0, null), pt(1, 3), pt(2, null)], undefined, undefined, 100, 10)).toEqual(
			[]
		);
	});

	it('rounds coordinates to two decimals', () => {
		const d = sparkPath([pt(0, 0), pt(1, 1), pt(3, 2)], 0, 3, 100, 10);
		expect(d).toEqual(['M0 10L33.33 6.67L100 3.33']);
	});
});

describe('formatChartValue', () => {
	it.each([
		[21.4, 'en', '21.4'],
		[21.456, 'en', '21.46'],
		[21.4, 'es', '21,4'],
		[1234.5, 'en', '1,234.5'],
		[0, 'en', '0']
	])('%d in %s', (n, locale, want) => {
		expect(formatChartValue(n, locale)).toBe(want);
	});
});

describe('chartSummary', () => {
	it('gives the last, lowest and highest number and when the line starts', () => {
		const s = chartSummary([pt(0, 3), pt(1, null), pt(2, 9), pt(3, 5), pt(4, 7)]);
		expect(s).toEqual({ last: 7, low: 3, high: 9, since: pt(0, 3).t });
	});

	it('is null without a number', () => {
		expect(chartSummary([])).toBeNull();
	});
});
