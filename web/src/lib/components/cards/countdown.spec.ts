import { describe, expect, it } from 'vitest';
import { targetInstant } from '#lib/config/time.js';
import { formatRemaining, remainingParts } from './countdown.js';

describe('targetInstant', () => {
	it.each([
		// Madrid is UTC+1 in winter and UTC+2 in summer.
		['2027-01-15T12:00', 'Europe/Madrid', Date.UTC(2027, 0, 15, 11, 0)],
		['2027-07-15T12:00', 'Europe/Madrid', Date.UTC(2027, 6, 15, 10, 0)],
		['2027-07-15T12:00', 'UTC', Date.UTC(2027, 6, 15, 12, 0)],
		['2027-07-15T12:00', 'Asia/Tokyo', Date.UTC(2027, 6, 15, 3, 0)],
		['2027-07-15T12:00', 'America/New_York', Date.UTC(2027, 6, 15, 16, 0)],
		// The day Madrid's clocks go forward (2027-03-28 02:00 -> 03:00): 02:30 does not exist.
		['2027-03-28T02:30', 'Europe/Madrid', Date.UTC(2027, 2, 28, 1, 30)],
		// New York: 02:30 on 2027-03-14 is skipped (EST to EDT): the offset from before, EST.
		['2027-03-14T02:30', 'America/New_York', Date.UTC(2027, 2, 14, 7, 30)],
		// Repeated times take the earlier instant (the first pass, summer time).
		['2027-11-07T01:30', 'America/New_York', Date.UTC(2027, 10, 7, 5, 30)],
		['2027-10-31T02:30', 'Europe/Madrid', Date.UTC(2027, 9, 31, 0, 30)],
		['2027-11-07T01:30', 'Asia/Tokyo', Date.UTC(2027, 10, 6, 16, 30)]
	])('%s in %s', (target, zone, want) => {
		expect(targetInstant(target, zone)).toBe(want);
	});

	it('an empty zone is the viewer’s own', () => {
		expect(targetInstant('2027-07-15T12:00', '')).toBe(new Date(2027, 6, 15, 12, 0).getTime());
	});

	it.each(['', '2027-07-15', '2027-02-29T10:00', '2027-13-01T10:00', '2027-01-01T24:00', 'x'])(
		'refuses %j',
		(target) => {
			expect(targetInstant(target, 'UTC')).toBeNull();
		}
	);

	it('refuses an unknown zone', () => {
		expect(targetInstant('2027-07-15T12:00', 'Mars/Olympus')).toBeNull();
	});
});

describe('remainingParts', () => {
	const min = 60_000;
	it.each([
		[(3 * 1440 + 5 * 60 + 7) * min + 30_000, { days: 3, hours: 5, minutes: 7 }],
		[59 * min, { days: 0, hours: 0, minutes: 59 }],
		[1440 * min, { days: 1, hours: 0, minutes: 0 }],
		[min, { days: 0, hours: 0, minutes: 1 }],
		// Less than a minute left is still not done.
		[1000, { days: 0, hours: 0, minutes: 0 }]
	])('%d ms', (ms, want) => {
		expect(remainingParts(ms)).toEqual({ ...want, done: false });
	});

	it.each([0, -1, -86_400_000])('%d ms is done', (ms) => {
		expect(remainingParts(ms)).toEqual({ days: 0, hours: 0, minutes: 0, done: true });
	});
});

describe('formatRemaining', () => {
	const p = { days: 12, hours: 3, minutes: 5, done: false };
	it('formats units in English', () => {
		expect(formatRemaining(p, 'en')).toEqual({ days: '12 days', hours: '3h', minutes: '5m' });
	});
	it('singular day', () => {
		expect(formatRemaining({ ...p, days: 1 }, 'en').days).toBe('1 day');
	});
	it('formats units in Spanish', () => {
		expect(formatRemaining(p, 'es').days).toBe('12 días');
	});
});
