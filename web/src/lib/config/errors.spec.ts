import { describe, expect, it } from 'vitest';
import en from '#lib/i18n/en.json';
import { problemKey, SERVER_CODES } from './errors';

describe('problemKey', () => {
	it.each(SERVER_CODES)('%s has an en translation', (code) => {
		expect(Object.keys(en)).toContain(problemKey(code));
	});

	it('falls back to a generic key for unknown codes', () => {
		expect(problemKey('something_new')).toBe('problem.unknown');
		expect(Object.keys(en)).toContain('problem.unknown');
	});
});
