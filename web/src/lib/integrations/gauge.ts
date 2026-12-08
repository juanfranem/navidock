// The `gauge` view (ADR 0059): round meters. The server already checked and
// cleaned the value (integration.CheckValueWith); this reader applies the same
// rules on the shared cases in internal/integration/testdata/gauge-cases.json
// so the UI never shows a shape it does not expect, and ignores keys it does
// not know.
import type { Manifest } from '#lib/api/integrations.js';
import { integrationText } from './text.js';
import { LEVELS, percent, type Level } from './views.js';

/** One meter: `label` is data text, `labelKey` a key of the card's manifest texts. */
export interface GaugeItem {
	label?: string;
	labelKey?: string;
	/** A whole number, 0 to 100: how full the ring is. */
	percent: number;
	value?: number;
	unit?: string;
	level?: Level;
}

export interface Gauge {
	items: GaugeItem[];
}

const MAX_ITEMS = 8;
const MAX_LABEL = 100;
const MAX_UNIT = 16;
/** Largest size of a number the checkers keep (Go's maxAbsNumber). */
export const MAX_ABS_NUMBER = 1e15;

export const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);

/** A string field: '' when absent or null, undefined when it is something else. */
export function text(v: unknown): string | undefined {
	if (v === undefined || v === null) return '';
	return typeof v === 'string' ? v : undefined;
}

/** `s` trimmed and cut to `max` characters. */
export const clip = (s: string, max: number): string => [...s.trim()].slice(0, max).join('').trim();

/** A finite number of at most 10^15 in size. */
export const bounded = (v: unknown): v is number =>
	typeof v === 'number' && Number.isFinite(v) && Math.abs(v) <= MAX_ABS_NUMBER;

/**
 * `gauge` data, or null when it is not one (a bad percent, both label kinds).
 * Items without a label, or whose labelKey `hasKey` does not know, are dropped.
 */
export function readGauge(data: unknown, hasKey: (key: string) => boolean): Gauge | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const items: GaugeItem[] = [];
	for (const raw of data.items) {
		if (items.length === MAX_ITEMS) break;
		if (!isObject(raw)) return null;
		const label = text(raw.label);
		const labelKey = text(raw.labelKey);
		const unit = text(raw.unit);
		const level = text(raw.level);
		const pct = raw.percent;
		if (label === undefined || labelKey === undefined || unit === undefined) return null;
		if (level === undefined) return null;
		if (typeof pct !== 'number' || !Number.isInteger(pct) || pct < 0 || pct > 100) return null;
		if (label !== '' && labelKey !== '') return null;
		const item: GaugeItem = { percent: pct };
		const name = clip(label, MAX_LABEL);
		if (name) item.label = name;
		else if (labelKey !== '' && hasKey(labelKey)) item.labelKey = labelKey;
		else continue;
		if (bounded(raw.value)) {
			item.value = raw.value;
			const u = clip(unit, MAX_UNIT);
			if (u) item.unit = u;
		}
		if ((LEVELS as readonly string[]).includes(level)) item.level = level as Level;
		items.push(item);
	}
	return { items };
}

/** What a meter is called: its label, or its labelKey's text in `locale`. */
export function gaugeLabel(item: GaugeItem, manifest: Manifest | undefined, locale: string) {
	return item.label ?? integrationText(manifest, item.labelKey ?? '', locale);
}

/** A value in the locale: at most 1 decimal, compact above 99,999. */
export function formatGaugeValue(n: number, locale: string): string {
	if (Math.abs(n) > 99_999) {
		return new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(
			n
		);
	}
	return new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(n);
}

/** The text in the middle of a meter: the value with its unit, else the percentage. */
export function gaugeText(item: Pick<GaugeItem, 'percent' | 'value' | 'unit'>, locale: string) {
	if (item.value === undefined) return percent(item.percent, locale);
	const v = formatGaugeValue(item.value, locale);
	return item.unit ? `${v}\u00a0${item.unit}` : v;
}
