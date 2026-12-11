import { describe, expect, it } from 'vitest';
import type { ValueResult } from '#lib/api/integrations.js';
import { statusOf } from './cardStatus.js';

const value = { data: {} };
const result = (over: Partial<ValueResult>): ValueResult => ({
	value,
	fetchedAt: '2026-01-01T00:00:00Z',
	stale: false,
	error: null,
	...over
});
const err = { code: 'upstream', at: '2026-01-01T00:00:00Z' };

describe('statusOf', () => {
	const cases: [string, Parameters<typeof statusOf>[0], string][] = [
		['no result yet', {}, 'loading'],
		['no result, values unreachable', { unreachable: true }, 'error'],
		['a fresh value', { result: result({}) }, 'ok'],
		['a value marked stale', { result: result({ stale: true }) }, 'stale'],
		['an error and no value', { result: result({ value: null, error: err }) }, 'error'],
		[
			'a missing key',
			{ result: result({ value: null, error: { ...err, code: 'missing_secret' } }) },
			'error'
		],
		['an error over an old value', { result: result({ error: err, stale: true }) }, 'stale'],
		['an error over a value not marked stale', { result: result({ error: err }) }, 'stale'],
		['a value the card cannot read', { result: result({}), invalid: true }, 'error'],
		[
			'an error over a value the card cannot read',
			{ result: result({ error: err, stale: true }), invalid: true },
			'error'
		],
		['a result wins over unreachable', { result: result({}), unreachable: true }, 'ok']
	];
	it.each(cases)('%s', (_name, input, want) => {
		expect(statusOf(input)).toBe(want);
	});
});
