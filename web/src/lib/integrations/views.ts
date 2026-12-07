// Data shapes of the integration views (ADR 0017). The server already checked
// and cleaned every value; these readers only make sure the UI never breaks
// on a shape it does not expect (an older or newer server).
import type { FetchError } from '#lib/api/integrations.js';
import type { MessageKey } from '#lib/i18n/index.js';

export interface ListItem {
	title: string;
	url?: string;
	source?: string;
	time?: string;
	summary?: string;
}

export interface ForecastDay {
	date: string;
	condition: string;
	min: number;
	max: number;
	precipProb?: number;
}

export interface Forecast {
	place: string;
	issuedAt?: string;
	days: ForecastDay[];
}

const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);
const str = (v: unknown) => (typeof v === 'string' && v !== '' ? v : undefined);
const num = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : undefined);

/** `list` data, or null when it is not a list. Items without a title are dropped. */
export function readList(data: unknown): ListItem[] | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const out: ListItem[] = [];
	for (const raw of data.items) {
		if (!isObject(raw) || !str(raw.title)) continue;
		const item: ListItem = { title: raw.title as string };
		for (const k of ['url', 'source', 'time', 'summary'] as const) {
			const v = str(raw[k]);
			if (v) item[k] = v;
		}
		out.push(item);
	}
	return out;
}

/** `forecast` data, or null when it is not a forecast. Days missing a number are dropped. */
export function readForecast(data: unknown): Forecast | null {
	if (!isObject(data) || !Array.isArray(data.days)) return null;
	const days: ForecastDay[] = [];
	for (const raw of data.days) {
		if (!isObject(raw)) continue;
		const date = str(raw.date);
		const min = num(raw.min);
		const max = num(raw.max);
		if (!date || min === undefined || max === undefined) continue;
		const day: ForecastDay = { date, condition: condition(str(raw.condition)), min, max };
		const p = num(raw.precipProb);
		if (p !== undefined) day.precipProb = p;
		days.push(day);
	}
	const f: Forecast = { place: str(data.place) ?? '', days };
	const issued = str(data.issuedAt);
	if (issued) f.issuedAt = issued;
	return f;
}

/** The weather vocabulary (ADR 0017), in the order the Go side lists it. */
export const CONDITIONS = [
	'clear',
	'partly-cloudy',
	'cloudy',
	'overcast',
	'fog',
	'drizzle',
	'rain',
	'showers',
	'thunderstorm',
	'snow',
	'sleet',
	'hail',
	'windy',
	'unknown'
] as const;
export type Condition = (typeof CONDITIONS)[number];

/** A known condition; anything else is "unknown". */
export function condition(c: string | undefined): Condition {
	return (CONDITIONS as readonly string[]).includes(c ?? '') ? (c as Condition) : 'unknown';
}

export const conditionKey = (c: string | undefined): MessageKey => `condition.${condition(c)}`;

/** Fetch error codes the UI translates (ADR 0017); M4d adds missing_secret. */
export const ERROR_CODES = [
	'not_configured',
	'upstream_unreachable',
	'upstream_timeout',
	'upstream_status',
	'upstream_unauthorized',
	'upstream_rate_limited',
	'invalid_response',
	'blocked_address',
	'invalid_value',
	'missing_secret',
	// Cards of external plugins, never fetched (ADR 0021).
	'not_installed',
	'plugin_error',
	'invalid_options'
] as const;

/** i18n key for a fetch error code; unknown codes get a generic text. */
export function errorKey(code: string): MessageKey {
	return (ERROR_CODES as readonly string[]).includes(code)
		? (`integration.error.${code}` as MessageKey)
		: 'integration.error.unknown';
}

/** The values an error text may use: the upstream status and the plugin id. */
export function errorParams(error: FetchError, type: string): { status: number | ''; id: string } {
	return { status: error.status ?? '', id: pluginId(type) ?? type };
}

const PLUGIN_TYPE = /^([a-z][a-z0-9-]{1,30})\.[a-z][a-z0-9-]{0,30}$/;

/**
 * The integration id of a card type of the form "<id>.<name>" (ADR 0014),
 * or null. Such a card is an integration card even when its plugin is not
 * installed: the server then answers why it cannot show it (ADR 0021).
 */
export function pluginId(type: string): string | null {
	return PLUGIN_TYPE.exec(type)?.[1] ?? null;
}

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
	['day', 86_400],
	['hour', 3_600],
	['minute', 60]
];

/** "5 minutes ago" for an RFC 3339 time, in `locale`; '' for a bad time. */
export function relativeTime(iso: string, now: number, locale: string): string {
	const at = Date.parse(iso);
	if (Number.isNaN(at)) return '';
	const seconds = Math.round((at - now) / 1000);
	const fmt = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
	for (const [unit, size] of UNITS) {
		if (Math.abs(seconds) >= size) return fmt.format(Math.trunc(seconds / size), unit);
	}
	return fmt.format(0, 'minute');
}

/** Short weekday for a YYYY-MM-DD date, read as a calendar day (no time zone shift). */
export function weekday(date: string, locale: string): string {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
	if (!m) return date;
	const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
	return new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' }).format(d);
}
