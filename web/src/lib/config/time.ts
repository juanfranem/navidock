// Time zone and wall-clock helpers shared by the clock and countdown cards and
// by the config validator. Intl only; no network.

/** Whether this browser knows an IANA time zone name. */
export function isTimeZone(zone: string): boolean {
	if (zone === '') return false;
	try {
		new Intl.DateTimeFormat('en', { timeZone: zone });
		return true;
	} catch {
		return false;
	}
}

const TARGET = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/;
const DAY = 86_400_000;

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
 * the target is not a real date and time or the zone is unknown.
 *
 * A time that clocks repeat takes the earlier instant; a time they skip uses
 * the offset from before the change (so 02:30 becomes 03:30). This is the
 * "compatible" rule, and what the browser does for the viewer's own zone.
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
	// The offsets a day before and a day after bracket any single clock change.
	const before = wallClock(asUTC - DAY, zone) - (asUTC - DAY);
	const after = wallClock(asUTC + DAY, zone) - (asUTC + DAY);
	const matches = [...new Set([before, after])]
		.map((offset) => asUTC - offset)
		.filter((t) => wallClock(t, zone) === asUTC);
	// No match: the time is skipped.
	return matches.length > 0 ? Math.min(...matches) : asUTC - before;
}
