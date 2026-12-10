import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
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

describe('shared skeleton', () => {
	const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8');
	it('is one class in card.css, used by integration cards', () => {
		expect(read('../components/cards/card.css')).toContain('.skeleton-bar');
		const card = read('../components/cards/IntegrationCard.svelte');
		expect(card).toContain('skeleton-bar');
		expect(card).not.toContain('@keyframes pulse');
	});
});
