import { readFileSync } from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { parseSource, sourceURL } from './sources';

// The cases Go's plugin.ParseSource runs too, so both sides accept the same input.
const file = path.join(
	import.meta.dirname,
	'../../../../internal/plugin/testdata/source-cases.json'
);
const cases = JSON.parse(readFileSync(file, 'utf8')) as {
	input: string;
	canonical?: string;
	error?: string;
}[];

describe('parseSource (shared cases)', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(10);
	});

	it.each(cases)('$input', (c) => {
		expect(parseSource(c.input)).toBe(c.error ? null : c.canonical);
	});
});

describe('sourceURL', () => {
	it('links canonical sources to their GitHub page only', () => {
		expect(sourceURL('github.com/acme/demo')).toBe('https://github.com/acme/demo');
		expect(sourceURL('javascript:alert(1)')).toBeNull();
		expect(sourceURL('github.com/acme/demo/../x')).toBeNull();
	});
});
