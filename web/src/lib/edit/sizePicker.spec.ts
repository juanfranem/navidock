import { describe, expect, it } from 'vitest';
import { DEFAULT_LIMITS, sizeAllowed, sizeFromKey, sizeLabel } from './sizePicker.js';

describe('sizeFromKey', () => {
	const narrow = { minW: 1, maxW: 2, minH: 2, maxH: 3 };
	it.each([
		['right', { w: 1, h: 1 }, 'ArrowRight', DEFAULT_LIMITS, { w: 2, h: 1 }],
		['left', { w: 3, h: 2 }, 'ArrowLeft', DEFAULT_LIMITS, { w: 2, h: 2 }],
		['down', { w: 2, h: 1 }, 'ArrowDown', DEFAULT_LIMITS, { w: 2, h: 2 }],
		['up', { w: 2, h: 3 }, 'ArrowUp', DEFAULT_LIMITS, { w: 2, h: 2 }],
		['stops at the right edge', { w: 4, h: 1 }, 'ArrowRight', DEFAULT_LIMITS, { w: 4, h: 1 }],
		['stops at the top edge', { w: 1, h: 1 }, 'ArrowUp', DEFAULT_LIMITS, { w: 1, h: 1 }],
		['stops at the max width', { w: 2, h: 2 }, 'ArrowRight', narrow, { w: 2, h: 2 }],
		['stops at the min height', { w: 1, h: 2 }, 'ArrowUp', narrow, { w: 1, h: 2 }],
		['moves down inside limits', { w: 1, h: 2 }, 'ArrowDown', narrow, { w: 1, h: 3 }],
		['ignores other keys', { w: 1, h: 1 }, 'a', DEFAULT_LIMITS, null]
	])('%s', (_name, cur, key, limits, want) => {
		expect(sizeFromKey(cur, key, limits)).toEqual(want);
	});
});

describe('sizeAllowed', () => {
	const limits = { minW: 1, maxW: 2, minH: 1, maxH: 4 };
	it.each([
		[1, 1, true],
		[2, 4, true],
		[3, 1, false],
		[0, 1, false],
		[1, 5, false]
	])('%i x %i -> %s', (w, h, want) => {
		expect(sizeAllowed(w, h, limits)).toBe(want);
	});
});

describe('sizeLabel', () => {
	it('joins width and height with a multiplication sign', () => {
		expect(sizeLabel(2, 1)).toBe('2 × 1');
	});
});
