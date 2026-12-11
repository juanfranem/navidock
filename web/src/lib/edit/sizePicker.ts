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

/**
 * The grid size nearest to a dragged corner: the start size plus the drag
 * measured in units (one cell plus its gap), rounded, kept inside the limits.
 */
export function snapSize(
	start: { w: number; h: number },
	dx: number,
	dy: number,
	unit: { w: number; h: number },
	limits: SizeLimits
): { w: number; h: number } {
	const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
	const w = unit.w > 0 ? Math.round(start.w + dx / unit.w) : start.w;
	const h = unit.h > 0 ? Math.round(start.h + dy / unit.h) : start.h;
	return { w: clamp(w, limits.minW, limits.maxW), h: clamp(h, limits.minH, limits.maxH) };
}
