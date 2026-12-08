// The `status` view (ADR 0042): rows with a state, space used and a
// temperature. The server already checked and cleaned the value
// (integration.CheckValue); this reader applies the same rules on the shared
// cases in internal/integration/testdata/status-cases.json so the UI never
// shows a shape it does not expect, and ignores keys it does not know.
import type { MessageKey } from '#lib/i18n/index.js';

/** The state vocabulary, in the order the Go side lists it (integration.States). */
export const STATES = [
	'ok',
	'running',
	'paused',
	'stopped',
	'warning',
	'error',
	'unknown'
] as const;
export type State = (typeof STATES)[number];

export interface Usage {
	used: number;
	total: number;
}

export interface StatusRow {
	name: string;
	state: State;
	usage?: Usage;
	temp?: number;
	url?: string;
}

export interface Status {
	summary?: StatusRow;
	items: StatusRow[];
}

const MAX_ITEMS = 50;
const MAX_NAME = 100;

const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);
const whole = (v: unknown, lo: number, hi: number): v is number =>
	typeof v === 'number' && Number.isInteger(v) && v >= lo && v <= hi;

/** A known state; anything else is "unknown". */
export function state(s: unknown): State {
	return (STATES as readonly unknown[]).includes(s) ? (s as State) : 'unknown';
}

export const stateKey = (s: State): MessageKey => `status.${state(s)}`;

function usage(v: unknown): Usage | undefined {
	if (!isObject(v) || !whole(v.total, 1, 2 ** 53)) return undefined;
	return whole(v.used, 0, v.total) ? { used: v.used, total: v.total } : undefined;
}

function webURL(v: unknown): string | undefined {
	if (typeof v !== 'string') return undefined;
	try {
		const u = new URL(v);
		const ok = (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '';
		return ok && !u.username && !u.password ? v : undefined;
	} catch {
		return undefined;
	}
}

function row(v: unknown): StatusRow | null {
	if (!isObject(v) || typeof v.name !== 'string') return null;
	const name = [...v.name.trim()].slice(0, MAX_NAME).join('').trim();
	if (!name) return null;
	const r: StatusRow = { name, state: state(v.state) };
	const u = usage(v.usage);
	if (u) r.usage = u;
	if (whole(v.temp, -40, 150)) r.temp = v.temp;
	const url = webURL(v.url);
	if (url) r.url = url;
	return r;
}

/** `status` data, or null when it is not one. Rows without a name are dropped. */
export function readStatus(data: unknown): Status | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const items: StatusRow[] = [];
	for (const raw of data.items) {
		if (items.length === MAX_ITEMS) break;
		const r = row(raw);
		if (r) items.push(r);
	}
	const out: Status = { items };
	const summary = row(data.summary);
	if (summary) out.summary = summary;
	return out;
}

const BYTE_UNITS = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte', 'petabyte'] as const;

/** "7.6 / 12 TB": decimal units picked from the total, as Unraid shows them. */
export function formatUsage(u: Usage, locale: string): string {
	const exp = Math.min(Math.max(Math.floor(Math.log10(u.total) / 3), 0), BYTE_UNITS.length - 1);
	const f = 1000 ** exp;
	const opts = { maximumFractionDigits: 1 };
	const used = new Intl.NumberFormat(locale, opts).format(u.used / f);
	const total = new Intl.NumberFormat(locale, {
		...opts,
		style: 'unit',
		unit: BYTE_UNITS[exp]
	}).format(u.total / f);
	return `${used} / ${total}`;
}

/** Whole percentage used, for the bar. */
export const usagePercent = (u: Usage): number => Math.round((u.used / u.total) * 100);

/** "34°C" in the locale. */
export function formatTemp(c: number, locale: string): string {
	return new Intl.NumberFormat(locale, { style: 'unit', unit: 'celsius' }).format(c);
}
