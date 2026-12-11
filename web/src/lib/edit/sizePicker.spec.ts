import { describe, expect, it } from 'vitest';
import { DEFAULT_LIMITS, sizeAllowed, sizeFromKey, sizeLabel, snapSize } from './sizePicker.js';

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

describe('snapSize', () => {
	const unit = { w: 100, h: 50 };
	const narrow = { minW: 2, maxW: 3, minH: 1, maxH: 2 };
	it.each([
		['no drag', { w: 2, h: 2 }, 0, 0, DEFAULT_LIMITS, { w: 2, h: 2 }],
		['just under half a unit stays', { w: 2, h: 2 }, 49, 24, DEFAULT_LIMITS, { w: 2, h: 2 }],
		['half a unit rounds up', { w: 2, h: 2 }, 50, 25, DEFAULT_LIMITS, { w: 3, h: 3 }],
		['width only', { w: 1, h: 1 }, 100, 0, DEFAULT_LIMITS, { w: 2, h: 1 }],
		['height only', { w: 1, h: 1 }, 0, 100, DEFAULT_LIMITS, { w: 1, h: 3 }],
		['negative drag', { w: 3, h: 3 }, -100, -50, DEFAULT_LIMITS, { w: 2, h: 2 }],
		[
			'half a unit back rounds toward the larger',
			{ w: 3, h: 3 },
			-50,
			-25,
			DEFAULT_LIMITS,
			{ w: 3, h: 3 }
		],
		['clamps at the minimum', { w: 2, h: 2 }, -900, -900, DEFAULT_LIMITS, { w: 1, h: 1 }],
		['clamps at the maximum', { w: 2, h: 2 }, 900, 900, DEFAULT_LIMITS, { w: 4, h: 4 }],
		['clamps to narrow limits', { w: 2, h: 1 }, 900, 900, narrow, { w: 3, h: 2 }],
		['clamps up to a raised minimum', { w: 2, h: 1 }, -900, -900, narrow, { w: 2, h: 1 }]
	])('%s', (_name, start, dx, dy, limits, want) => {
		expect(snapSize(start, dx, dy, unit, limits)).toEqual(want);
	});
});
