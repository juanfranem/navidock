import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import en from '#lib/i18n/en.json';
import es from '#lib/i18n/es.json';
import {
	STATES,
	formatTemp,
	formatUsage,
	readStatus,
	stateKey,
	usagePercent,
	type State
} from './status.js';

interface Case {
	name: string;
	data: unknown;
	want: unknown;
	ts?: unknown;
}

// The same file the Go tests run (internal/integration/value_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/status-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared status cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(10);
	});

	for (const c of cases) {
		it(c.name, () => {
			expect(readStatus(c.data)).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	it('keeps at most 50 rows', () => {
		const items = Array.from({ length: 60 }, (_, i) => ({ name: `d${i}`, state: 'ok' }));
		expect(readStatus({ items })?.items).toHaveLength(50);
	});
});

describe('states', () => {
	it('matches the Go vocabulary and has a text in every language', () => {
		expect(STATES).toEqual(['ok', 'running', 'paused', 'stopped', 'warning', 'error', 'unknown']);
		for (const s of STATES) {
			expect(Object.hasOwn(en, stateKey(s))).toBe(true);
			expect(Object.hasOwn(es, stateKey(s))).toBe(true);
		}
		expect(stateKey('lava' as State)).toBe('status.unknown');
	});
});

describe('formatting', () => {
	it.each([
		[7_600_000_000_000, 12_000_000_000_000, 'en', '7.6 / 12 TB'],
		[7_600_000_000_000, 12_000_000_000_000, 'es', '7,6 / 12 TB'],
		[3_100_000_000_000, 4_000_000_000_000, 'en', '3.1 / 4 TB'],
		[120_000_000_000, 500_000_000_000, 'en', '120 / 500 GB'],
		[0, 1_000_000_000_000_000, 'en', '0 / 1 PB'],
		[512, 900, 'en', '512 / 900 byte'],
		[1_500, 2_000, 'en', '1.5 / 2 kB'],
		[42_000, 4_000_000_000_000_000_000, 'en', '0 / 4,000 PB']
	])('usage %d of %d in %s', (used, total, locale, want) => {
		expect(formatUsage({ used, total }, locale)).toBe(want);
	});

	it('rounds the bar percentage', () => {
		expect(usagePercent({ used: 7_600, total: 12_000 })).toBe(63);
		expect(usagePercent({ used: 0, total: 1 })).toBe(0);
		expect(usagePercent({ used: 1, total: 1 })).toBe(100);
	});

	it('formats temperatures in the locale', () => {
		expect(formatTemp(34, 'en')).toBe('34°C');
		expect(formatTemp(-5, 'es')).toMatch(/^-5\s?°C$/);
	});
});
