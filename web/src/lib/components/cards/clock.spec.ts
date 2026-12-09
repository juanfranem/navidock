import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatClock, formatZones, isTimeZone, nextTickDelay, startTicking } from './clock.js';

// 2026-03-08 14:05:09 UTC: a Sunday.
const NOW = new Date(Date.UTC(2026, 2, 8, 14, 5, 9, 250));

describe('isTimeZone', () => {
	it.each([
		['Europe/Madrid', true],
		['UTC', true],
		['America/Argentina/Buenos_Aires', true],
		['Mars/Olympus', false],
		['', false]
	])('%s → %s', (zone, ok) => {
		expect(isTimeZone(zone)).toBe(ok);
	});
});

describe('formatClock', () => {
	it('uses the zone, 24 h', () => {
		const f = formatClock(NOW, { timeZone: 'Europe/Madrid', hour: '24' }, 'en');
		expect(f!.time).toBe('15:05');
		expect(f!.date).toContain('Sunday');
		expect(f!.date).toContain('March');
	});

	it('uses another zone', () => {
		expect(formatClock(NOW, { timeZone: 'Asia/Tokyo', hour: '24' }, 'en')!.time).toBe('23:05');
	});

	it('12 h and seconds', () => {
		const f = formatClock(NOW, { timeZone: 'UTC', hour: '12', showSeconds: true }, 'en')!;
		expect(f.time.replace(/\s/g, ' ')).toBe('2:05:09 PM');
	});

	it('24 h never shows 24:xx at midnight', () => {
		const midnight = new Date(Date.UTC(2026, 2, 8, 0, 3, 0));
		expect(formatClock(midnight, { timeZone: 'UTC', hour: '24' }, 'en')!.time).toBe('00:03');
	});

	it('follows the language for the date', () => {
		const f = formatClock(NOW, { timeZone: 'UTC' }, 'es')!;
		expect(f.date).toContain('domingo');
		expect(f.date).toContain('marzo');
	});

	it('the date can be turned off', () => {
		expect(formatClock(NOW, { timeZone: 'UTC', showDate: false }, 'en')!.date).toBe('');
	});

	it('empty zone is the viewer zone', () => {
		expect(formatClock(NOW, {}, 'en')).not.toBeNull();
	});

	it('unknown zone gives null', () => {
		expect(formatClock(NOW, { timeZone: 'Mars/Olympus' }, 'en')).toBeNull();
	});
});

describe('formatZones', () => {
	it('one row per city with its label or the zone city name', () => {
		const rows = formatZones(
			NOW,
			{
				hour: '24',
				zones: [
					{ timeZone: 'Europe/Madrid', label: 'Home' },
					{ timeZone: 'America/Argentina/Buenos_Aires' },
					{ timeZone: 'Asia/Tokyo' }
				]
			},
			'en'
		);
		expect(rows.map((r) => [r.label, r.face?.time])).toEqual([
			['Home', '15:05'],
			['Buenos Aires', '11:05'],
			['Tokyo', '23:05']
		]);
	});

	it('keeps the date unless it is turned off', () => {
		const o = { zones: [{ timeZone: 'UTC' }] };
		expect(formatZones(NOW, o, 'en')[0].face!.date).toContain('Sunday');
		expect(formatZones(NOW, { ...o, showDate: false }, 'en')[0].face!.date).toBe('');
	});

	it('an unknown zone is a row without a face', () => {
		const rows = formatZones(NOW, { zones: [{ timeZone: 'Mars/Olympus' }] }, 'en');
		expect(rows).toEqual([{ label: 'Olympus', timeZone: 'Mars/Olympus', face: null }]);
	});

	it('no zones, no rows', () => {
		expect(formatZones(NOW, {}, 'en')).toEqual([]);
	});
});

describe('nextTickDelay', () => {
	it('to the next second with seconds', () => {
		expect(nextTickDelay(NOW.getTime(), true)).toBe(750);
	});
	it('to the next minute without', () => {
		expect(nextTickDelay(NOW.getTime(), false)).toBe(60_000 - 9_250);
	});
	it('on the boundary waits a whole period', () => {
		expect(nextTickDelay(60_000, false)).toBe(60_000);
		expect(nextTickDelay(1000, true)).toBe(1000);
	});
});

describe('startTicking', () => {
	afterEach(() => vi.useRealTimers());

	it('ticks now, every second with seconds, and stops', () => {
		vi.useFakeTimers();
		vi.setSystemTime(NOW);
		const onTick = vi.fn();
		const stop = startTicking(onTick, true);
		expect(onTick).toHaveBeenCalledTimes(1);
		vi.advanceTimersByTime(750);
		expect(onTick).toHaveBeenCalledTimes(2);
		vi.advanceTimersByTime(2000);
		expect(onTick).toHaveBeenCalledTimes(4);
		stop();
		expect(vi.getTimerCount()).toBe(0);
		vi.advanceTimersByTime(10_000);
		expect(onTick).toHaveBeenCalledTimes(4);
	});

	it('ticks on the minute without seconds', () => {
		vi.useFakeTimers();
		vi.setSystemTime(NOW);
		const onTick = vi.fn();
		const stop = startTicking(onTick, false);
		vi.advanceTimersByTime(50_000);
		expect(onTick).toHaveBeenCalledTimes(1);
		vi.advanceTimersByTime(1_000);
		expect(onTick).toHaveBeenCalledTimes(2);
		stop();
		expect(vi.getTimerCount()).toBe(0);
	});
});
