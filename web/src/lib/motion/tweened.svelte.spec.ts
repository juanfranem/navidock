import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('esm-env', () => ({ BROWSER: true, DEV: false, NODE: false }));

// Svelte's Tween only runs in a browser: give it a window and frames from fake timers.
beforeEach(() => {
	vi.useFakeTimers();
	vi.stubGlobal('window', globalThis);
	vi.stubGlobal('requestAnimationFrame', (fn: (t: number) => void) =>
		setTimeout(() => fn(performance.now()), 16)
	);
	vi.stubGlobal('document', {});
	vi.stubGlobal('getComputedStyle', () => ({ getPropertyValue: () => '400ms' }));
	vi.resetModules();
});
afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

async function load() {
	const { NumberTween, decimalsOf } = await import('./tweened.svelte.js');
	return { NumberTween, decimalsOf };
}

describe('tweened', () => {
	it('shows the first value at once, passes through others, ends on the new one', async () => {
		const { NumberTween } = await load();
		const shown = new NumberTween(10);
		expect(shown.value).toBe(10);

		shown.to(20);
		await vi.advanceTimersByTimeAsync(200);
		expect(shown.value).toBeGreaterThan(10);
		expect(shown.value).toBeLessThan(20);

		await vi.advanceTimersByTimeAsync(400);
		expect(shown.value).toBe(20);
	});
});

describe('decimalsOf', () => {
	it.each([
		['21', 0],
		['21.5', 1],
		['-3.25', 2],
		['12 °C', undefined],
		['', undefined]
	])('%j', async (text, want) => {
		const { decimalsOf } = await load();
		expect(decimalsOf(text)).toBe(want);
	});
});
