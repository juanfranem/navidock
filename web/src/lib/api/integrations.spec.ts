import { describe, expect, it } from 'vitest';
import { parseResult } from './integrations.js';

describe('parseResult stat', () => {
	it('keeps the label keys of a stat', () => {
		const r = parseResult({
			value: { data: {}, stat: { value: '30', unit: 'min', labelKeys: 'statusOL statusCHRG' } }
		});
		expect(r?.value?.stat).toEqual({ value: '30', unit: 'min', labelKeys: 'statusOL statusCHRG' });
	});

	it('ignores label keys that are not a string', () => {
		const r = parseResult({ value: { data: {}, stat: { value: '1', labelKeys: ['a'] } } });
		expect(r?.value?.stat).toEqual({ value: '1' });
	});
});
