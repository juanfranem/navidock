import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { formatCount, readCounts } from './counts.js';

interface Case {
	name: string;
	keys?: string[];
	data: unknown;
	want: unknown;
	ts?: unknown;
}

// The same file the Go tests run (internal/integration/value_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/counts-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared counts cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(20);
	});

	for (const c of cases) {
		it(c.name, () => {
			const keys = c.keys ?? [];
			const got = readCounts(c.data, (k) => keys.includes(k));
			expect(got).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	it('keeps at most 20 items', () => {
		const items = Array.from({ length: 25 }, (_, i) => ({ label: `L${i}`, value: i }));
		expect(readCounts({ items }, () => false)?.items).toHaveLength(20);
	});
});

describe('formatCount', () => {
	it.each([
		[0, 'en', '0', '0'],
		[1234, 'en', '1,234', '1,234'],
		[12345, 'en', '12,345', '12,345'],
		[12345, 'es', '12.345', '12.345'],
		[99_999, 'en', '99,999', '99,999'],
		[1_234_567, 'en', '1.2M', '1,234,567'],
		[1_234_567, 'es', '1,2 M', '1.234.567'],
		[2 ** 53 - 1, 'en', '9007.2T', '9,007,199,254,740,991']
	])('%d in %s', (n, locale, short, full) => {
		expect(formatCount(n, locale)).toEqual({ short, full });
	});
});
