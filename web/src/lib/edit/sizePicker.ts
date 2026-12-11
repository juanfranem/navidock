/** The sizes a card type allows, in grid cells (both ends included). */
export interface SizeLimits {
	minW: number;
	maxW: number;
	minH: number;
	maxH: number;
}

/** Every card type allows 1 to 4 today (config validation). */
export const DEFAULT_LIMITS: SizeLimits = { minW: 1, maxW: 4, minH: 1, maxH: 4 };

export function sizeAllowed(w: number, h: number, l: SizeLimits): boolean {
	return w >= l.minW && w <= l.maxW && h >= l.minH && h <= l.maxH;
}

/** "2 × 1": what the picker announces. */
export function sizeLabel(w: number, h: number): string {
	return `${w} × ${h}`;
}

const STEPS: Record<string, [number, number]> = {
	ArrowRight: [1, 0],
	ArrowLeft: [-1, 0],
	ArrowDown: [0, 1],
	ArrowUp: [0, -1]
};

/**
 * The size an arrow key moves to, kept inside the limits (it stops at an edge
 * or at a disabled size), or null for any other key.
 */
export function sizeFromKey(
	current: { w: number; h: number },
	key: string,
	limits: SizeLimits
): { w: number; h: number } | null {
	const step = STEPS[key];
	if (!step) return null;
	const w = current.w + step[0];
	const h = current.h + step[1];
	return sizeAllowed(w, h, limits) ? { w, h } : { ...current };
}
