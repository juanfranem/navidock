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
