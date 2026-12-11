import { describe, expect, it } from 'vitest';
import { sparklinePath } from './sparkline.js';

describe('sparklinePath', () => {
	it('is empty without two readings', () => {
		expect(sparklinePath([], 40, 12)).toBe('');
		expect(sparklinePath([5], 40, 12)).toBe('');
		expect(sparklinePath([null, 5, null], 40, 12)).toBe('');
	});

	it('draws a flat series in the middle', () => {
		expect(sparklinePath([3, 3, 3], 40, 12)).toBe('M1 6L20 6L39 6');
	});

	it('draws a rising series from the bottom to the top', () => {
		expect(sparklinePath([0, 5, 10], 40, 12)).toBe('M1 11L20 6L39 1');
	});

	it('breaks the line at a hole', () => {
		expect(sparklinePath([0, 10, null, 0, 10], 40, 12)).toBe('M1 11L10.5 1M29.5 11L39 1');
	});

	it('stays inside the box', () => {
		const nums = sparklinePath([-1e9, 4, 1e9], 50, 20)
			.match(/-?\d+(\.\d+)?/g)!
			.map(Number);
		for (const n of nums) expect(n).toBeGreaterThanOrEqual(0);
		expect(Math.max(...nums)).toBeLessThanOrEqual(50);
	});
});
