// Durations come from the CSS tokens in theme.css (ADR 0086), so reduced
// motion and custom CSS also act on motion driven by JavaScript.

/** Milliseconds in a CSS time such as "200ms" or "0.2s"; 0 when it is not one. */
export function parseDuration(text: string): number {
	const m = /^(\d*\.?\d+)(ms|s)$/.exec(text.trim());
	if (!m) return 0;
	return Math.round(Number(m[1]) * (m[2] === 's' ? 1000 : 1));
}

export type MotionToken = 'fast' | 'base' | 'slow';

/** The duration of a motion token on <html>, in milliseconds. */
export function motionMs(token: MotionToken): number {
	if (typeof document === 'undefined') return 0;
	return parseDuration(
		getComputedStyle(document.documentElement).getPropertyValue(`--motion-${token}`)
	);
}
