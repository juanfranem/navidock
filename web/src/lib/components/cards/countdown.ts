import { isTimeZone } from './clock.js';

const TARGET = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/;

interface Wall {
	y: number;
	mo: number;
	d: number;
	h: number;
	mi: number;
}

/** The parts of "YYYY-MM-DDTHH:MM" when it is a real calendar date and time. */
function parseTarget(target: string): Wall | null {
	const m = TARGET.exec(target);
	if (!m) return null;
	const [y, mo, d, h, mi] = m.slice(1).map(Number);
	const check = new Date(0);
	check.setUTCFullYear(y, mo - 1, d);
	check.setUTCHours(h, mi, 0, 0);
	if (
		check.getUTCFullYear() !== y ||
		check.getUTCMonth() !== mo - 1 ||
		check.getUTCDate() !== d ||
		check.getUTCHours() !== h ||
		check.getUTCMinutes() !== mi
	) {
		return null;
	}
	return { y, mo, d, h, mi };
}

/** The wall-clock time `t` shows in a zone, as if it were UTC. */
function wallClock(t: number, timeZone: string): number {
	const parts = new Intl.DateTimeFormat('en-US', {
		timeZone,
		hourCycle: 'h23',
		year: 'numeric',
		month: 'numeric',
		day: 'numeric',
		hour: 'numeric',
		minute: 'numeric',
		second: 'numeric'
	}).formatToParts(t);
	const n = (type: string) => Number(parts.find((p) => p.type === type)?.value);
	return Date.UTC(n('year'), n('month') - 1, n('day'), n('hour'), n('minute'), n('second'));
}

/**
 * The instant (ms since the epoch) of a "YYYY-MM-DDTHH:MM" wall-clock target
 * in a zone, or in the viewer's own zone when the zone is empty. Null when
 * the target is not a real date and time or the zone is unknown. A time that
 * a clock change skips uses the offset from before the change.
 */
export function targetInstant(target: string, zone: string): number | null {
	const w = parseTarget(target);
	if (!w) return null;
	if (zone === '') {
		const local = new Date(2000, w.mo - 1, w.d, w.h, w.mi);
		local.setFullYear(w.y);
		return local.getTime();
	}
	if (!isTimeZone(zone)) return null;
	const wall = new Date(0);
	wall.setUTCFullYear(w.y, w.mo - 1, w.d);
	wall.setUTCHours(w.h, w.mi, 0, 0);
	const asUTC = wall.getTime();
	// The offset is probed at a first guess, then again where that lands, so
	// a target on the far side of a clock change still gets the right offset.
	const guess = asUTC - (wallClock(asUTC, zone) - asUTC);
	return asUTC - (wallClock(guess, zone) - guess);
}

export interface Remaining {
	days: number;
	hours: number;
	minutes: number;
	done: boolean;
}

/** Whole days, hours and minutes left; zero or past is done. */
export function remainingParts(ms: number): Remaining {
	if (ms <= 0) return { days: 0, hours: 0, minutes: 0, done: true };
	const total = Math.floor(ms / 60_000);
	return {
		days: Math.floor(total / 1440),
		hours: Math.floor((total % 1440) / 60),
		minutes: total % 60,
		done: false
	};
}

/** The three parts as text in the UI language (Intl units, so plurals are right). */
export function formatRemaining(
	p: Remaining,
	lang: string
): { days: string; hours: string; minutes: string } {
	const unit = (unitName: string, unitDisplay: 'long' | 'narrow', n: number) =>
		new Intl.NumberFormat(lang, { style: 'unit', unit: unitName, unitDisplay }).format(n);
	return {
		days: unit('day', 'long', p.days),
		hours: unit('hour', 'narrow', p.hours),
		minutes: unit('minute', 'narrow', p.minutes)
	};
}
