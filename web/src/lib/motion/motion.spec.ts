import { describe, expect, it } from 'vitest';
import { parseDuration } from './motion.js';

describe('parseDuration', () => {
	it.each([
		['200ms', 200],
		['0.2s', 200],
		['0s', 0],
		[' 120ms ', 120],
		['', 0],
		['fast', 0],
		['12px', 0]
	])('%j -> %d', (text, ms) => {
		expect(parseDuration(text)).toBe(ms);
	});
});
