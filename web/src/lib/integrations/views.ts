// Data shapes of the integration views (ADR 0017). The server already checked
// and cleaned every value; these readers only make sure the UI never breaks
// on a shape it does not expect (an older or newer server).
import type { FetchError, Manifest } from '#lib/api/integrations.js';
import type { MessageKey } from '#lib/i18n/index.js';
import { integrationText } from './text.js';

export interface ListItem {
	/** The item's target for host actions (M17d); never shown. */
	id?: string;
	title: string;
	/** A key of the card's manifest texts naming the item (ADR 0045). */
	titleKey?: string;
	url?: string;
	source?: string;
	time?: string;
	/** How `time` is written: see styledTime; absent means the relative time. */
	timeStyle?: TimeStyle;
	summary?: string;
	level?: Level;
	/**
	 * A YouTube thumbnail URL (M7e; see THUMBNAIL), a card image reference
	 * (ADR 0047; see CARD_IMAGE and cardImageURL) or, on cards whose type has
	 * `remoteImages`, an https image URL (ADR 0067; see isRemoteImageURL).
	 */
	image?: string;
	/** Cover proportions with a card image reference; absent is `wide` (ADR 0064). */
	shape?: ListShape;
}

/** The `level` of `list` items (ADR 0024), in the order the Go side lists them. */
export const LEVELS = ['info', 'warning', 'error'] as const;
export type Level = (typeof LEVELS)[number];

/** The `timeStyle` of `list` items, as Go's integration.TimeStyles. */
export const TIME_STYLES = ['day', 'dayTime'] as const;
export type TimeStyle = (typeof TIME_STYLES)[number];

export const levelKey = (l: Level): MessageKey => `integration.level.${l}`;

/**
 * The only image a `list` item may carry (M7e, Q1 = B): a YouTube thumbnail
 * of a well-formed video id. Same pattern as Go's integration.ThumbnailPattern
 * (shared cases in internal/integration/testdata/list-cases.json).
 */
export const THUMBNAIL = /^https:\/\/i\.ytimg\.com\/vi\/[A-Za-z0-9_-]{11}\/mqdefault\.jpg$/;

const REMOTE_IMAGE_SHAPE = /^https:\/\/([A-Za-z0-9.-]+)(?::443)?(?:[/?][!-~]*)?$/;
const DNS_LABEL = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/;
const TOP_LABEL = /^(?:[A-Za-z]{2,63}|[Xx][Nn]--[A-Za-z0-9-]{1,59})$/;

/**
 * Whether `s` may be loaded as the image of a list item of a card type with
 * `remoteImages` (ADR 0067, M13d1), as Go's integration.IsRemoteImageURL:
 * https, at most 2048 characters of printable ASCII, no userinfo, fragment or
 * backslash, a DNS name with a dot (never an IP address, `localhost` or
 * `*.localhost`) and no port or 443.
 */
export function isRemoteImageURL(s: string): boolean {
	if (s.length > 2048 || /[#\\]/.test(s)) return false;
	const m = REMOTE_IMAGE_SHAPE.exec(s);
	if (!m) return false;
	const host = m[1].toLowerCase();
	if (host.length > 253 || host === 'localhost' || host.endsWith('.localhost')) return false;
	const labels = host.split('.');
	const top = labels[labels.length - 1];
	return (
		labels.length >= 2 &&
		TOP_LABEL.test(top) &&
		!SPECIAL_USE.includes(top) &&
		!(top === 'arpa' && labels[labels.length - 2] === 'home') &&
		labels.every((l) => DNS_LABEL.test(l))
	);
}

/** Names that are not on the public internet, as Go's specialUseSuffix (`home.arpa` too). */
const SPECIAL_USE = ['local', 'lan', 'internal', 'test', 'invalid', 'example', 'localdomain'];

/** An image target (ADR 0047), as Go's integration.ImageTargetPattern. */
export const IMAGE_TARGET = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;

/**
 * The other image a `list` item may carry (ADR 0047): a reference to an image
 * target of the item's own card, as Go's integration.CardImagePattern.
 */
export const CARD_IMAGE = /^card-image:([A-Za-z0-9][A-Za-z0-9._-]{0,63})$/;

/**
 * The same-origin URL of a card's image target (ADR 0047); `v` changes it to
 * load a fresh image (the route answers `no-store`); `live` asks for a frame
 * fetched less than 2 s ago (ADR 0048).
 */
export function cardImageURL(cardId: string, target: string, v?: number, live = false): string {
	const q = new URLSearchParams({ target });
	if (live) q.set('live', '1');
	if (v !== undefined) q.set('v', String(v));
	return `/api/cards/${encodeURIComponent(cardId)}/image?${q}`;
}

/**
 * Where a list item's image loads from: a card image reference becomes the
 * card's own image route; a YouTube thumbnail or a remote https image stays as
 * is and is `remote`. (`readList` already dropped remote images of cards
 * without `remoteImages`.)
 */
export function listImage(
	image: string | undefined,
	cardId: string
): { src: string; remote: boolean } | undefined {
	if (!image) return undefined;
	const ref = CARD_IMAGE.exec(image);
	if (ref) return { src: cardImageURL(cardId, ref[1]), remote: false };
	return THUMBNAIL.test(image) || isRemoteImageURL(image)
		? { src: image, remote: true }
		: undefined;
}

/** `image` view data (ADR 0047). */
export interface ImageData {
	target: string;
	alt?: string;
}

/**
 * `image` data, or null without a valid target. Shared cases with the Go
 * check: internal/integration/testdata/image-cases.json.
 */
export function readImage(data: unknown): ImageData | null {
	if (!isObject(data)) return null;
	const target = str(data.target);
	if (!target || !IMAGE_TARGET.test(target)) return null;
	const out: ImageData = { target };
	const alt = str(data.alt);
	if (alt) out.alt = alt;
	return out;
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

/**
 * `list` data, or null when it is not a list. Items without a title are
 * dropped; a `titleKey` is kept only if `known` (the manifest's English keys)
 * has it; `remoteImages` is the card type's flag (ADR 0067). Shared cases
 * with the Go check: internal/integration/testdata/list-cases.json.
 */
export function readList(
	data: unknown,
	known: (key: string) => boolean = () => false,
	opts: { remoteImages?: boolean } = {}
): ListItem[] | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const out: ListItem[] = [];
	for (const raw of data.items) {
		if (!isObject(raw) || !str(raw.title)) continue;
		const item: ListItem = { title: raw.title as string };
		const id = str(raw.id);
		if (id && ITEM_ID.test(id)) item.id = id;
		const key = str(raw.titleKey);
		if (key && known(key)) item.titleKey = key;
		for (const k of ['url', 'source', 'time', 'summary'] as const) {
			const v = str(raw[k]);
			if (v) item[k] = v;
		}
		if ((LEVELS as readonly unknown[]).includes(raw.level)) item.level = raw.level as Level;
		if ((TIME_STYLES as readonly unknown[]).includes(raw.timeStyle))
			item.timeStyle = raw.timeStyle as TimeStyle;
		const image = str(raw.image);
		if (
			image &&
			(THUMBNAIL.test(image) ||
				CARD_IMAGE.test(image) ||
				(opts.remoteImages === true && isRemoteImageURL(image)))
		)
			item.image = image;
		if (
			item.image &&
			CARD_IMAGE.test(item.image) &&
			(LIST_SHAPES as readonly unknown[]).includes(raw.shape)
		)
			item.shape = raw.shape as ListShape;
		out.push(item);
	}
	return out;
}

/** What a list or progress item is called: its titleKey's text in `locale`, else its title. */
export function listTitle(
	item: { title: string; titleKey?: string },
	manifest: Manifest | undefined,
	locale: string
): string {
	if (!item.titleKey || !manifest) return item.title;
	return integrationText(manifest, item.titleKey, locale);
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

/** The `progress` item states (ADR 0024), in the order the Go side lists them. */
export const STATES = ['active', 'paused', 'queued', 'warning', 'error', 'done'] as const;
export type State = (typeof STATES)[number];

export const stateKey = (s: State): MessageKey => `integration.state.${s}`;

export interface ProgressItem {
	/** The service's id of the row, the target of its actions (M17b). */
	id?: string;
	title: string;
	/** A key of the card's manifest texts that names the item; `title` is the fallback (ADR 0071). */
	titleKey?: string;
	subtitle?: string;
	summary?: string;
	url?: string;
	/** Integer percentage, 0–100. */
	progress?: number;
	state?: State;
	/** RFC 3339: when it ends or finishes. */
	eta?: string;
	/** A card image reference: the cover shown beside the row (ADR 0064). */
	image?: string;
	shape?: Shape;
}

const MAX_PROGRESS_ITEMS = 50;
const WEB_URL = /^https?:\/\//i;
/** The form of an item id, as integration.StatusIDPattern. */
const ITEM_ID = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,254}$/;

/**
 * `progress` data (ADR 0024), or null when it is not one. Mirrors the Go
 * check (shared cases in internal/integration/testdata/progress-cases.json):
 * items without a title are skipped, wrong optional fields dropped; a
 * `titleKey` is kept only if `known` (the manifest's English keys) has it.
 */
export function readProgress(
	data: unknown,
	known: (key: string) => boolean = () => false
): ProgressItem[] | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const out: ProgressItem[] = [];
	for (const raw of data.items) {
		if (out.length === MAX_PROGRESS_ITEMS) break;
		if (!isObject(raw) || !str(raw.title)) continue;
		const item: ProgressItem = { title: raw.title as string };
		const key = str(raw.titleKey);
		if (key && known(key)) item.titleKey = key;
		for (const k of ['subtitle', 'summary'] as const) {
			const v = str(raw[k]);
			if (v) item[k] = v;
		}
		const url = str(raw.url);
		if (url && WEB_URL.test(url)) item.url = url;
		const id = str(raw.id);
		if (id && ITEM_ID.test(id)) item.id = id;
		const p = num(raw.progress);
		if (p !== undefined && Number.isInteger(p) && p >= 0 && p <= 100) item.progress = p;
		if ((STATES as readonly unknown[]).includes(raw.state)) item.state = raw.state as State;
		const eta = str(raw.eta);
		if (eta && !Number.isNaN(Date.parse(eta))) item.eta = eta;
		const image = cardImageRef(raw.image);
		if (image) item.image = image;
		const shape = shapeOf(raw.shape);
		if (shape) item.shape = shape;
		out.push(item);
	}
	return out;
}

/** The `shape` of a cover (ADR 0064): 2:3 or 1:1; Go's integration.Shapes. */
export const SHAPES = ['poster', 'square'] as const;
export type Shape = (typeof SHAPES)[number];

/** The `shape` of a `list` item: the covers' shapes plus `wide`; Go's integration.ListShapes. */
export const LIST_SHAPES = ['poster', 'square', 'wide'] as const;
export type ListShape = (typeof LIST_SHAPES)[number];

const shapeOf = (v: unknown): Shape | undefined =>
	(SHAPES as readonly unknown[]).includes(v) ? (v as Shape) : undefined;

/** A card image reference, only; anything else is not an image (ADR 0064). */
const cardImageRef = (v: unknown): string | undefined => {
	const s = str(v);
	return s && CARD_IMAGE.test(s) ? s : undefined;
};

export interface PosterItem {
	title: string;
	subtitle?: string;
	/** RFC 3339, shown relative. */
	time?: string;
	url?: string;
	/** A card image reference (ADR 0047); read with `cardImageTarget`. */
	image?: string;
	shape?: Shape;
}

const MAX_POSTER_ITEMS = 24;

/** The target of a card image reference, or undefined. */
export function cardImageTarget(image: string | undefined): string | undefined {
	return image ? CARD_IMAGE.exec(image)?.[1] : undefined;
}

/**
 * `posters` data (ADR 0064), or null when it is not one. Mirrors the Go check
 * (shared cases in internal/integration/testdata/posters-cases.json): items
 * without a title are skipped, wrong optional fields dropped, and an image is
 * only a card image reference.
 */
export function readPosters(data: unknown): PosterItem[] | null {
	if (!isObject(data) || !Array.isArray(data.items)) return null;
	const out: PosterItem[] = [];
	for (const raw of data.items) {
		if (out.length === MAX_POSTER_ITEMS) break;
		if (!isObject(raw) || !str(raw.title)) continue;
		const item: PosterItem = { title: raw.title as string };
		const subtitle = str(raw.subtitle);
		if (subtitle) item.subtitle = subtitle;
		const time = str(raw.time);
		if (time && !Number.isNaN(Date.parse(time))) item.time = time;
		const url = str(raw.url);
		if (url && WEB_URL.test(url)) item.url = url;
		const image = cardImageRef(raw.image);
		if (image) item.image = image;
		const shape = shapeOf(raw.shape);
		if (shape) item.shape = shape;
		out.push(item);
	}
	return out;
}

/**
 * Keys for the tiles of a posters grid (ADR 0064): a tile with a cover is
 * keyed by its target, so a refetch that reorders items does not reload the
 * covers that stay; the others by title. Repeats (episodes of one series share
 * a cover) get an occurrence number, so keys are unique.
 */
export function posterKeys(items: PosterItem[]): string[] {
	const seen = new Map<string, number>();
	return items.map((item) => {
		const base = cardImageTarget(item.image) ?? `title:${item.title}`;
		const n = seen.get(base) ?? 0;
		seen.set(base, n + 1);
		return `${base}#${n}`;
	});
}

/** "42%" (en) or "42 %" (es) for an integer percentage, in `locale`. */
export function percent(p: number, locale: string): string {
	return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 }).format(
		p / 100
	);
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
	// The key lacks a permission the card needs; may name it (ADR 0066).
	'missing_permission',
	'blocked_address',
	'invalid_value',
	'missing_secret',
	// A private integration's card asked for by a guest (ADR 0045).
	'sign_in_required',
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

/** Refusals of a card action with texts of their own (ADR 0043 Decision 5). */
const ACTION_REFUSALS = [
	'rate_limited',
	'action_not_allowed',
	'actions_disabled',
	'login_required',
	'unauthenticated'
];

/**
 * i18n key for a failed card action: its own text for a refusal, else the
 * card error text of the upstream code (ADR 0017).
 */
export function actionErrorKey(code: string): MessageKey {
	return ACTION_REFUSALS.includes(code) ? (`actions.error.${code}` as MessageKey) : errorKey(code);
}

/** Same shape the host keeps a permission name to (ADR 0066). */
const PERMISSION_NAME = /^[A-Za-z][A-Za-z0-9_.: -]{0,63}$/;

/** The permission a missing_permission error names; '' when none or implausible. */
export function permissionName(error: FetchError): string {
	return error.code === 'missing_permission' && PERMISSION_NAME.test(error.permission ?? '')
		? (error.permission ?? '')
		: '';
}

/** i18n key of a fetch error; a missing permission without a name has its own text. */
export function errorMessageKey(error: FetchError): MessageKey {
	return error.code === 'missing_permission' && !permissionName(error)
		? 'integration.error.missing_permission_unnamed'
		: errorKey(error.code);
}

/** The values an error text may use: the upstream status, the plugin id and the permission. */
export function errorParams(
	error: FetchError,
	type: string
): { status: number | ''; id: string; permission: string } {
	return {
		status: error.status ?? '',
		id: pluginId(type) ?? type,
		permission: permissionName(error)
	};
}

/** Stands for the permission name while a message is translated, to show it as code. */
export const PERMISSION_MARK = '';

/** The text before and after the permission mark; the name goes between them. */
export function splitPermission(text: string): [string, string] {
	const i = text.indexOf(PERMISSION_MARK);
	return i < 0 ? [text, ''] : [text.slice(0, i), text.slice(i + 1)];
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

/** The calendar day (as a UTC midnight, in ms) that instant `ms` falls on in `timeZone`. */
function dayIn(ms: number, timeZone?: string): number {
	const p = new Intl.DateTimeFormat('en-CA', {
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		timeZone
	}).format(ms);
	return Date.parse(p + 'T00:00:00Z');
}

/**
 * A list item's time written by its `timeStyle` (ADR 0017 additive key), in the
 * viewer's language: `dayTime` is weekday, day, month and hour in `timeZone`
 * (default: the viewer's); `day` is weekday, day and month of the UTC date of
 * `iso`, so an all-day event is the same day for everyone. Today and tomorrow
 * are written as that word. '' for a bad time.
 */
export function styledTime(
	iso: string,
	style: TimeStyle,
	now: number,
	locale: string,
	timeZone?: string
): string {
	const at = Date.parse(iso);
	if (Number.isNaN(at)) return '';
	const day = style === 'day';
	const itemDay = day ? dayIn(at, 'UTC') : dayIn(at, timeZone);
	const offset = Math.round((itemDay - dayIn(now, timeZone)) / 86_400_000);
	const hour: Intl.DateTimeFormatOptions = day
		? {}
		: { hour: 'numeric', minute: '2-digit', timeZone };
	const hourText = day ? '' : new Intl.DateTimeFormat(locale, hour).format(at);
	if (offset === 0 || offset === 1) {
		const word = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(offset, 'day');
		const cap = word.charAt(0).toLocaleUpperCase(locale) + word.slice(1);
		return day ? cap : `${cap}, ${hourText}`;
	}
	return new Intl.DateTimeFormat(locale, {
		weekday: 'short',
		day: 'numeric',
		month: 'short',
		...(day ? { timeZone: 'UTC' } : { hour: 'numeric', minute: '2-digit', timeZone })
	}).format(at);
}

/** Short weekday for a YYYY-MM-DD date, read as a calendar day (no time zone shift). */
export function weekday(date: string, locale: string): string {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
	if (!m) return date;
	const d = new Date(Date.UTC(+m[1], +m[2] - 1, +m[3]));
	return new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' }).format(d);
}

/**
 * Whether a failed card action's message still belongs to what the card
 * shows: true until the card's value is fetched again (a new fetchedAt). Polls
 * rebuild the results but serve the same fetchedAt while the value is cached.
 */
export function failureCurrent(
	fetchedAt: string | null,
	result: { fetchedAt: string | null } | undefined
): boolean {
	return (result?.fetchedAt ?? null) === fetchedAt;
}
