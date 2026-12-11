import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { toasts } from './toasts.svelte.js';

beforeEach(() => {
	vi.useFakeTimers();
	toasts.clear();
});
afterEach(() => vi.useRealTimers());

describe('push', () => {
	it('adds messages, keeps at most three and drops the oldest', () => {
		for (const text of ['a', 'b', 'c', 'd']) toasts.push({ kind: 'ok', text });
		expect(toasts.items.map((i) => i.text)).toEqual(['b', 'c', 'd']);
	});

	it('does not add an identical message twice', () => {
		toasts.push({ kind: 'ok', text: 'Saved' });
		toasts.push({ kind: 'ok', text: 'Saved' });
		toasts.push({ kind: 'error', text: 'Saved' });
		expect(toasts.items).toHaveLength(2);
	});
});

describe('timers', () => {
	it('removes ok after 4 s and error after 8 s', () => {
		toasts.push({ kind: 'ok', text: 'a' });
		toasts.push({ kind: 'error', text: 'b' });
		vi.advanceTimersByTime(3999);
		expect(toasts.items).toHaveLength(2);
		vi.advanceTimersByTime(1);
		expect(toasts.items.map((i) => i.text)).toEqual(['b']);
		vi.advanceTimersByTime(3999);
		expect(toasts.items).toHaveLength(1);
		vi.advanceTimersByTime(1);
		expect(toasts.items).toHaveLength(0);
	});

	it('pauses while hovered or focused and resumes with the time left', () => {
		toasts.push({ kind: 'ok', text: 'a' });
		const id = toasts.items[0].id;
		vi.advanceTimersByTime(3000);
		toasts.pause(id, 'hover');
		vi.advanceTimersByTime(60000);
		expect(toasts.items).toHaveLength(1);
		toasts.resume(id, 'hover');
		vi.advanceTimersByTime(999);
		expect(toasts.items).toHaveLength(1);
		vi.advanceTimersByTime(1);
		expect(toasts.items).toHaveLength(0);
	});

	it('stays paused until both hover and focus are gone', () => {
		toasts.push({ kind: 'ok', text: 'a' });
		const id = toasts.items[0].id;
		toasts.pause(id, 'focus');
		toasts.pause(id, 'hover');
		toasts.resume(id, 'hover');
		vi.advanceTimersByTime(60000);
		expect(toasts.items).toHaveLength(1);
		toasts.resume(id, 'focus');
		vi.advanceTimersByTime(4000);
		expect(toasts.items).toHaveLength(0);
	});

	it('dismiss removes at once and cancels the timer', () => {
		toasts.push({ kind: 'ok', text: 'a' });
		toasts.dismiss(toasts.items[0].id);
		expect(toasts.items).toHaveLength(0);
		expect(vi.getTimerCount()).toBe(0);
	});
});
