import { readFileSync } from 'node:fs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import {
	blockingActions,
	formatGaugeValue,
	gaugeLabel,
	gaugeText,
	readGauge,
	uptime,
	uptimeParts
} from './gauge.js';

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
		new URL('../../../../internal/integration/testdata/gauge-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared gauge cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(20);
	});

	for (const c of cases) {
		it(c.name, () => {
			const keys = c.keys ?? [];
			const got = readGauge(c.data, (k) => keys.includes(k));
			expect(got).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	it('keeps at most 8 items', () => {
		const items = Array.from({ length: 12 }, (_, i) => ({ label: `L${i}`, percent: i }));
		expect(readGauge({ items }, () => false)?.items).toHaveLength(8);
	});
});

describe('formatGaugeValue', () => {
	it.each([
		[13.1, 'en', '13.1'],
		[13.1, 'es', '13,1'],
		[13.14, 'en', '13.1'],
		[13.16, 'en', '13.2'],
		[0, 'en', '0'],
		[-2.5, 'en', '-2.5'],
		[1234.5, 'en', '1,234.5'],
		[99_999, 'en', '99,999'],
		[1_234_567, 'en', '1.2M'],
		[1_234_567, 'es', '1,2 M']
	])('%d in %s', (n, locale, want) => {
		// ICU separates the compact suffix with a no-break space.
		expect(formatGaugeValue(n, locale).replace(/\u00a0/g, ' ')).toBe(want);
	});
});

describe('gaugeText', () => {
	const nbsp = '\u00a0';
	it('shows the value with its unit, else the percentage', () => {
		expect(gaugeText({ percent: 82, value: 13.1, unit: 'GB' }, 'en')).toBe(`13.1${nbsp}GB`);
		expect(gaugeText({ percent: 82, value: 13.1, unit: 'GB' }, 'es')).toBe(`13,1${nbsp}GB`);
		expect(gaugeText({ percent: 82, value: 7 }, 'en')).toBe('7');
		expect(gaugeText({ percent: 37 }, 'en')).toBe('37%');
		expect(gaugeText({ percent: 37 }, 'es').replace(nbsp, ' ')).toBe('37 %');
	});
});

describe('gaugeLabel', () => {
	const manifest = {
		id: 'demo',
		version: '1',
		contract: 1,
		cards: [],
		i18n: { en: { memory: 'Memory' }, es: { memory: 'Memoria' } }
	} as unknown as Manifest;

	it('uses the label, else the key text in the locale', () => {
		expect(gaugeLabel({ label: 'CPU', percent: 1 }, manifest, 'es')).toBe('CPU');
		expect(gaugeLabel({ labelKey: 'memory', percent: 1 }, manifest, 'es')).toBe('Memoria');
		expect(gaugeLabel({ labelKey: 'memory', percent: 1 }, manifest, 'fr')).toBe('Memory');
	});
});

describe('upSince and the clock', () => {
	afterEach(() => vi.useRealTimers());
	const read = (upSince: string) =>
		readGauge({ items: [{ label: 'CPU', percent: 1 }], upSince }, () => false)?.upSince;

	it('keeps a time up to 5 minutes ahead of the clock, drops one further ahead', () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date('2026-12-09T12:00:00Z'));
		expect(read('2026-12-09T12:05:00Z')).toBe('2026-12-09T12:05:00Z');
		expect(read('2026-12-09T12:05:01Z')).toBeUndefined();
		expect(read('2026-12-09T14:05:00+02:00')).toBe('2026-12-09T12:05:00Z');
		expect(read('2026-12-09T11:59:59.999Z')).toBe('2026-12-09T11:59:59Z');
	});
});

describe('uptime', () => {
	const at = (s: string) => new Date(s).getTime();
	it.each([
		['2026-11-27T08:00:00Z', '2026-12-09T09:00:00Z', 12, 'day'],
		['2026-12-09T05:00:00Z', '2026-12-09T09:00:00Z', 4, 'hour'],
		['2026-12-09T08:20:00Z', '2026-12-09T09:00:00Z', 40, 'minute'],
		['2026-12-08T09:00:00Z', '2026-12-09T08:59:59Z', 23, 'hour'],
		['2026-12-09T08:59:30Z', '2026-12-09T09:00:00Z', 0, 'minute'],
		['2026-12-09T09:03:00Z', '2026-12-09T09:00:00Z', 0, 'minute']
	])('%s until %s is %d %s', (since, now, n, unit) => {
		expect(uptimeParts(since, at(now))).toEqual({ n, unit });
	});

	it('formats the largest whole unit in the locale', () => {
		expect(uptime('2026-11-27T08:00:00Z', at('2026-12-09T09:00:00Z'), 'en')).toBe('12 days');
		expect(uptime('2026-11-27T08:00:00Z', at('2026-12-09T09:00:00Z'), 'es')).toBe('12 días');
		expect(uptime('2026-12-09T08:00:00Z', at('2026-12-09T09:00:00Z'), 'en')).toBe('1 hour');
		expect(uptime('2026-12-09T08:59:00Z', at('2026-12-09T09:00:00Z'), 'es')).toBe('1 minuto');
	});
});

describe('blockingActions', () => {
	it('lists the blocking actions the server offered, in a fixed order', () => {
		expect(
			blockingActions({
				blocking: ['resumeBlocking', 'pause30m', 'pause5m', 'pauseIndef', 'pause', 'toggle']
			})
		).toEqual(['pause5m', 'pause30m', 'pauseIndef', 'resumeBlocking']);
		expect(blockingActions({ blocking: ['pause5m'] })).toEqual(['pause5m']);
	});

	it('is empty without actions or without the blocking target', () => {
		expect(blockingActions(undefined)).toEqual([]);
		expect(blockingActions({})).toEqual([]);
		expect(blockingActions({ queue: ['pause5m'] })).toEqual([]);
	});
});
