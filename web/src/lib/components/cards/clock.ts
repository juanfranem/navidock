import type { ClockOptions } from '#lib/config/types.js';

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

export interface ClockFace {
	time: string;
	/** Empty when the date is turned off. */
	date: string;
}

/**
 * The time (and date) in the card's zone and the UI language, or null when
 * the browser does not know the zone. An empty zone is the viewer's own.
 */
export function formatClock(now: Date, o: ClockOptions, lang: string): ClockFace | null {
	const timeZone = o.timeZone ? o.timeZone : undefined;
	if (timeZone !== undefined && !isTimeZone(timeZone)) return null;
	const hour: Intl.DateTimeFormatOptions =
		o.hour === '12' ? { hour12: true } : o.hour === '24' ? { hourCycle: 'h23' } : {};
	try {
		const time = new Intl.DateTimeFormat(lang, {
			timeZone,
			hour: 'numeric',
			minute: '2-digit',
			...(o.showSeconds ? { second: '2-digit' } : {}),
			...hour
		}).format(now);
		const date =
			o.showDate === false
				? ''
				: new Intl.DateTimeFormat(lang, {
						timeZone,
						weekday: 'long',
						day: 'numeric',
						month: 'long'
					}).format(now);
		return { time, date };
	} catch {
		return null;
	}
}

export interface ZoneRow {
	label: string;
	timeZone: string;
	/** Null when the browser does not know the zone. */
	face: ClockFace | null;
}

/** "America/Buenos_Aires" is shown as "Buenos Aires". */
function cityName(zone: string): string {
	return (zone.split('/').pop() ?? zone).replaceAll('_', ' ');
}

/** The rows of a world clock: one per city, in the order configured. */
export function formatZones(now: Date, o: ClockOptions, lang: string): ZoneRow[] {
	return (o.zones ?? []).map((z) => ({
		label: z.label || cityName(z.timeZone),
		timeZone: z.timeZone,
		face: formatClock(now, { ...o, timeZone: z.timeZone }, lang)
	}));
}

/** Milliseconds until the next second (or minute) boundary, never 0. */
export function nextTickDelay(nowMs: number, showSeconds: boolean): number {
	const period = showSeconds ? 1000 : 60_000;
	return period - (nowMs % period);
}

/**
 * Calls onTick now and at every boundary after it; the returned function
 * stops the timer.
 */
export function startTicking(onTick: (now: Date) => void, showSeconds: boolean): () => void {
	let timer: ReturnType<typeof setTimeout> | undefined;
	const tick = () => {
		const now = Date.now();
		onTick(new Date(now));
		timer = setTimeout(tick, nextTickDelay(now, showSeconds));
	};
	tick();
	return () => clearTimeout(timer);
}
