// The `chart` view (ADR 0059): small history lines. The server already checked
// and cleaned the value (integration.CheckValueWith); this reader applies the
// same rules on the shared cases in
// internal/integration/testdata/chart-cases.json so the UI never shows a shape
// it does not expect, and ignores keys it does not know.
import type { Manifest } from '#lib/api/integrations.js';
import { bounded, clip, isObject, text } from './gauge.js';
import { integrationText } from './text.js';

/** One sample: `t` an RFC 3339 time in UTC whole seconds, `v` a number or null for a hole. */
export interface ChartPoint {
	t: string;
	v: number | null;
}

/** One small history line; `label` is data text, `labelKey` a key of the card's manifest texts. */
export interface ChartSeries {
	label?: string;
	labelKey?: string;
	unit?: string;
	min?: number;
	max?: number;
	points: ChartPoint[];
}

export interface Chart {
	series: ChartSeries[];
}

const MAX_SERIES = 4;
const MAX_POINTS = 150;
const MAX_LABEL = 100;
const MAX_UNIT = 16;

const RFC3339 =
	/^(\d{4})-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/;

/** Seconds since the epoch of an RFC 3339 time, or null when it is not one. */
function seconds(t: unknown): number | null {
	if (typeof t !== 'string') return null;
	const m = RFC3339.exec(t);
	if (!m) return null;
	const [year, month, day] = [+m[1], +m[2], +m[3]];
	if (day > new Date(Date.UTC(year, month, 0)).getUTCDate()) return null;
	const ms = Date.parse(t);
	return Number.isNaN(ms) ? null : Math.floor(ms / 1000);
}

const iso = (s: number) => new Date(s * 1000).toISOString().replace('.000Z', 'Z');

/** The points a series keeps: ordered, with a hole only between two numbers, the newest 150. */
function readPoints(raw: unknown[]): ChartPoint[] | null {
	const pts: ChartPoint[] = [];
	let last = -Infinity;
	for (const p of raw) {
		if (!isObject(p)) return null;
		const s = seconds(p.t);
		if (s === null || s <= last) continue;
		if (p.v === null) pts.push({ t: iso(s), v: null });
		else if (bounded(p.v)) pts.push({ t: iso(s), v: p.v });
		else continue;
		last = s;
	}
	return trimHoles(pts.length > MAX_POINTS ? trimHoles(pts).slice(-MAX_POINTS) : pts);
}

function trimHoles(pts: ChartPoint[]): ChartPoint[] {
	let a = 0;
	let b = pts.length;
	while (a < b && pts[a].v === null) a++;
	while (b > a && pts[b - 1].v === null) b--;
	return pts.slice(a, b);
}

/**
 * `chart` data, or null when it is not one (both label kinds, no points, a
 * point that is not an object). An unknown labelKey is dropped, the series stays.
 */
export function readChart(data: unknown, hasKey: (key: string) => boolean): Chart | null {
	if (!isObject(data) || !Array.isArray(data.series)) return null;
	const series: ChartSeries[] = [];
	for (const raw of data.series) {
		if (series.length === MAX_SERIES) break;
		if (!isObject(raw)) return null;
		const label = text(raw.label);
		const labelKey = text(raw.labelKey);
		const unit = text(raw.unit);
		if (label === undefined || labelKey === undefined || unit === undefined) return null;
		if (!Array.isArray(raw.points)) return null;
		if (label !== '' && labelKey !== '') return null;
		const points = readPoints(raw.points);
		if (points === null) return null;
		const s: ChartSeries = { points };
		const name = clip(label, MAX_LABEL);
		if (name) s.label = name;
		else if (labelKey !== '' && hasKey(labelKey)) s.labelKey = labelKey;
		const u = clip(unit, MAX_UNIT);
		if (u) s.unit = u;
		if (bounded(raw.min) && bounded(raw.max) && raw.min < raw.max) {
			s.min = raw.min;
			s.max = raw.max;
		}
		series.push(s);
	}
	return { series };
}

/** What a line is called: its label, or its labelKey's text in `locale`; '' without either. */
export function seriesLabel(s: ChartSeries, manifest: Manifest | undefined, locale: string) {
	if (s.label) return s.label;
	return s.labelKey ? integrationText(manifest, s.labelKey, locale) : '';
}

/** A reading in the locale, at most 2 decimals. */
export function formatChartValue(n: number, locale: string): string {
	return new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(n);
}

/** The last, lowest and highest reading, and when the line starts; null without a number. */
export function chartSummary(
	points: ChartPoint[]
): { last: number; low: number; high: number; since: string } | null {
	const nums = points.flatMap((p) => (p.v === null ? [] : [p.v]));
	if (nums.length === 0) return null;
	return {
		last: nums[nums.length - 1],
		low: Math.min(...nums),
		high: Math.max(...nums),
		since: points[0].t
	};
}

const round = (n: number) => String(Number(n.toFixed(2)));

/**
 * The `d` of each unbroken stretch of the line, in a box `width` x `height`
 * (y grows downwards, so a larger value is higher up). x follows time, so an
 * uneven sampling is drawn as it was; y follows the fixed `min`/`max` (values
 * outside are clamped to it) or the data's own range, and a flat series sits
 * mid-height. A reading alone between two holes is a zero-length stretch (a
 * dot with round caps). With fewer than two numbers there is no line.
 */
export function sparkPath(
	points: ChartPoint[],
	min: number | undefined,
	max: number | undefined,
	width: number,
	height: number
): string[] {
	const nums = points.flatMap((p) => (p.v === null ? [] : [p.v]));
	if (nums.length < 2) return [];
	const lo = min !== undefined && max !== undefined ? min : Math.min(...nums);
	const hi = min !== undefined && max !== undefined ? max : Math.max(...nums);
	const t0 = Date.parse(points[0].t);
	const span = Date.parse(points[points.length - 1].t) - t0;
	const xy = (p: ChartPoint & { v: number }) => {
		const x = span > 0 ? ((Date.parse(p.t) - t0) / span) * width : 0;
		const f = hi > lo ? (Math.min(Math.max(p.v, lo), hi) - lo) / (hi - lo) : 0.5;
		return [round(x), round(height - f * height)] as const;
	};
	const out: string[] = [];
	let run: (readonly [string, string])[] = [];
	const flush = () => {
		if (run.length === 1) out.push(`M${run[0][0]} ${run[0][1]}h0`);
		else if (run.length > 1) out.push(run.map(([x, y], i) => `${i ? 'L' : 'M'}${x} ${y}`).join(''));
		run = [];
	};
	for (const p of points) {
		if (p.v === null) flush();
		else run.push(xy(p as ChartPoint & { v: number }));
	}
	flush();
	return out;
}
