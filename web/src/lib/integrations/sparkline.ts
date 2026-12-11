// A trend line as an SVG path (M22i): pure, no chart library. Only for a card
// whose value already holds a series; nothing is kept or invented here.

const PAD = 1;
const round = (n: number) => Number(n.toFixed(1));

/**
 * The `d` of a polyline through `points` inside a `width` × `height` box, with
 * a 1 px margin. A null is a hole: the line breaks there. Fewer than two
 * readings draw nothing (''). A flat series runs through the middle.
 */
export function sparklinePath(
	points: readonly (number | null)[],
	width: number,
	height: number
): string {
	const nums = points.filter((p): p is number => p !== null && Number.isFinite(p));
	if (nums.length < 2) return '';
	const lo = Math.min(...nums);
	const hi = Math.max(...nums);
	const w = width - 2 * PAD;
	const h = height - 2 * PAD;
	const step = points.length > 1 ? w / (points.length - 1) : 0;
	let d = '';
	let pen = false;
	points.forEach((p, i) => {
		if (p === null || !Number.isFinite(p)) {
			pen = false;
			return;
		}
		const x = round(PAD + i * step);
		const y = round(hi === lo ? height / 2 : PAD + h - ((p - lo) / (hi - lo)) * h);
		d += `${pen ? 'L' : 'M'}${x} ${y}`;
		pen = true;
	});
	return d;
}
