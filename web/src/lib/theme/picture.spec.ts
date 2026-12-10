import { describe, expect, it } from 'vitest';
import { pictureStyle } from './picture';

describe('pictureStyle', () => {
	it.each([
		['0123456789abcdef', false, 'url("/api/background?v=0123456789abcdef")'],
		['0123456789ABCDEF', false, undefined],
		['0123456789abcde', false, undefined],
		['0123456789abcdef0', false, undefined],
		['0123456789abcde");x', false, undefined],
		['', false, undefined],
		[undefined, false, undefined],
		['0123456789abcdef', true, undefined]
	])('%s (safe %s)', (version, safe, want) => {
		const got = pictureStyle(version, safe);
		if (want === undefined) expect(got).toBeUndefined();
		else
			expect(got).toEqual({
				property: '--page-picture',
				value: want,
				attribute: 'data-nd-picture'
			});
	});
});
