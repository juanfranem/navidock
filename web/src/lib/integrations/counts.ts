// The `counts` view (ADR 0024): a few named numbers. The server already
// checked and cleaned the value (integration.CheckValueWith); this reader
// applies the same rules on the shared cases in
// internal/integration/testdata/counts-cases.json so the UI never shows a
// shape it does not expect, and ignores keys it does not know.
import type { Manifest } from '#lib/api/integrations.js';
import { integrationText } from './text.js';

/** One named number: `label` is data text, `labelKey` a key of the card's manifest texts. */
export interface CountItem {
	label?: string;
	labelKey?: string;
	value: number;
	url?: string;
}

export interface Counts {
	items: CountItem[];
}

const MAX_ITEMS = 20;
const MAX_LABEL = 100;

const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);

/** A string field: '' when absent or null, undefined when it is something else. */
function text(v: unknown): string | undefined {
	if (v === undefined || v === null) return '';
	return typeof v === 'string' ? v : undefined;
}

function webURL(v: string): string | undefined {
	try {
		const u = new URL(v);
		const ok = (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '';
		return ok && !u.username && !u.password ? v : undefined;
	} catch {
		return undefined;
	}
}

/**
 * `counts` data, or null when it is not one (a bad value, both label kinds).
 * Items without a label, or whose labelKey `hasKey` does not know, are dropped.
 */
export function readCounts(data: unknown, hasKey: (key: string) => boolean): Counts | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const items: CountItem[] = [];
	for (const raw of data.items) {
		if (items.length === MAX_ITEMS) break;
		if (!isObject(raw)) return null;
		const label = text(raw.label);
		const labelKey = text(raw.labelKey);
		const url = text(raw.url);
		const value = raw.value;
		if (label === undefined || labelKey === undefined || url === undefined) return null;
		if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) return null;
		if (label !== '' && labelKey !== '') return null;
		const item: CountItem = { value };
		const name = [...label.trim()].slice(0, MAX_LABEL).join('').trim();
		if (name) item.label = name;
		else if (labelKey !== '' && hasKey(labelKey)) item.labelKey = labelKey;
		else continue;
		const href = url && webURL(url);
		if (href) item.url = href;
		items.push(item);
	}
	return { items };
}

/** Whether `key` is one of the manifest's English texts, which every labelKey must be. */
export function manifestKeys(manifest: Manifest | undefined): (key: string) => boolean {
	const i18n = manifest?.i18n ?? {};
	const en = Object.hasOwn(i18n, 'en') ? i18n.en : {};
	return (key) => Object.hasOwn(en, key);
}

/** What an item is called: its label, or its labelKey's text in `locale`. */
export function countLabel(item: CountItem, manifest: Manifest | undefined, locale: string) {
	return item.label ?? integrationText(manifest, item.labelKey ?? '', locale);
}

/** The number in the locale: `short` (compact above 99,999) to show, `full` for screen readers. */
export function formatCount(n: number, locale: string): { short: string; full: string } {
	const full = new Intl.NumberFormat(locale).format(n);
	if (n < 100_000) return { short: full, full };
	const short = new Intl.NumberFormat(locale, {
		notation: 'compact',
		maximumFractionDigits: 1
	}).format(n);
	return { short, full };
}
