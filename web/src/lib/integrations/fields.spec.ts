import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { Field } from '#lib/api/integrations.js';
import type { Problem } from '#lib/config/types.js';
import { canonicalOptions, defaultOptions, validateOptions } from './fields.js';

interface Case {
	name: string;
	fields: Field[];
	options: unknown;
	problems: Problem[];
	canonical?: unknown;
}

// The same file the Go tests run (internal/integration/fields_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/fields-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared field cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(30);
	});

	for (const c of cases) {
		it(c.name, () => {
			expect(validateOptions(c.fields, c.options, 'options')).toEqual(c.problems);
			// Like the Go side, canonicalOptions is only meant for options that validated.
			if (c.problems.length === 0) {
				const got = canonicalOptions(c.fields, c.options);
				if (c.canonical !== undefined) {
					expect(got).toEqual(c.canonical);
					expect(Object.keys(got)).toEqual(Object.keys(c.canonical as object));
				}
			}
		});
	}
});

describe('defaultOptions', () => {
	it('takes each default, copied', () => {
		const list = ['a'];
		const fields: Field[] = [
			{ key: 'n', type: 'number', labelKey: 'n', default: 3 },
			{ key: 't', type: 'text', labelKey: 't' },
			{ key: 'l', type: 'list', labelKey: 'l', items: 'text', maxItems: 2, default: list }
		];
		const got = defaultOptions(fields);
		expect(got).toEqual({ n: 3, l: ['a'] });
		expect(got.l).not.toBe(list);
	});
});

describe('inherited names', () => {
	it('never reads them as option values', () => {
		const fields: Field[] = [{ key: 'toString', type: 'text', labelKey: 't' }];
		expect(validateOptions(fields, {}, 'options')).toEqual([]);
		expect(canonicalOptions(fields, {})).toEqual({});
	});
});
