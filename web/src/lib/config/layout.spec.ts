import { describe, expect, it } from 'vitest';
import { boardColumns } from './layout';

describe('boardColumns', () => {
	it.each([
		[0, 1],
		[375, 1],
		[599, 1],
		[600, 2],
		[959, 2],
		[960, 3],
		[1279, 3],
		[1280, 4],
		[2560, 4]
	])('%i px -> %i columns', (width, want) => {
		expect(boardColumns(width)).toBe(want);
	});
});
