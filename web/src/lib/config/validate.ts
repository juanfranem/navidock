// Client-side mirror of internal/config/validate.go (ADR 0004), used to give
// inline form errors before saving. The server stays the authority; the
// shared table in testdata/cases.json keeps both sides in sync.
import { targetInstant } from './time.js';
import { isGlyphId } from '#lib/icons/glyphs.js';
import { SEARCH_ENGINES, SEARCH_SLOT } from './searchEngines.js';
import type {
	BookmarksOptions,
	ClockOptions,
	CountdownOptions,
	EmbedOptions,
	LinkOptions,
	NoteOptions,
	SearchOptions
} from './types.js';

export type FieldProblems<K extends string> = Partial<Record<K, string>>;

const SLUG = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const SCHEME = /^[A-Za-z][A-Za-z0-9+.-]*:/;

/** Length in Unicode code points, like Go's utf8.RuneCountInString. */
const runes = (s: string) => [...s].length;
/** Length in UTF-8 bytes, like Go's len(string). */
const bytes = (s: string) => new TextEncoder().encode(s).length;

function text(s: string, required: boolean, max: number): string | undefined {
	if (required && s.trim() === '') return 'required';
	if (runes(s) > max) return 'too_long';
	return undefined;
}

// Go's url.Parse refuses these; the browser's URL parser would quietly fix them.
// eslint-disable-next-line no-control-regex -- control characters are the point
const CONTROL = /[\x00-\x1f\x7f]/;
const BAD_ESCAPE = /%(?![0-9a-fA-F]{2})/;

/** Go checks % escapes everywhere except in the query, which it keeps as is. */
function badEscape(s: string): boolean {
	const hash = s.indexOf('#');
	const beforeHash = hash < 0 ? s : s.slice(0, hash);
	const q = beforeHash.indexOf('?');
	const checked = (q < 0 ? beforeHash : beforeHash.slice(0, q)) + (hash < 0 ? '' : s.slice(hash));
	return BAD_ESCAPE.test(checked);
}

/** Same rule as Go's IsWebURL: absolute http/https with a host. */
export function isWebURL(s: string): boolean {
	if (CONTROL.test(s) || badEscape(s)) return false;
	try {
		const u = new URL(s);
		return (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '';
	} catch {
		return false;
	}
}

function isImageURL(icon: string): boolean {
	const lower = icon.toLowerCase();
	return lower.startsWith('http://') || lower.startsWith('https://');
}

/** The destination of a link (link and bookmarks cards): the server's rules. */
function urlProblem(url: string): string | undefined {
	if (url === '') return 'required';
	if (bytes(url) > 2048) return 'too_long';
	return isWebURL(url) ? undefined : 'invalid_url';
}

/** The icon of a link (link and bookmarks cards): an image URL or a short text. */
function iconProblem(icon: string): string | undefined {
	if (isImageURL(icon)) {
		if (bytes(icon) > 2048) return 'too_long';
		return isWebURL(icon) ? undefined : 'invalid_url';
	}
	if (SCHEME.test(icon)) return 'invalid_url';
	return bytes(icon) > 32 ? 'too_long' : undefined;
}

export function validateLink(o: LinkOptions): FieldProblems<'label' | 'url' | 'icon'> {
	return compact({
		label: text(o.label, true, 100),
		url: urlProblem(o.url),
		icon: iconProblem(o.icon ?? '')
	});
}

const TIME_ZONE = /^[A-Za-z0-9_+/-]+$/;

/**
 * Same rules as the server. The server checks a time zone by shape only;
 * pass the browser's check as knownZone to also refuse names it does not know.
 */
function zoneProblem(
	zone: string,
	required: boolean,
	knownZone?: (zone: string) => boolean
): string | undefined {
	if (zone === '') return required ? 'required' : undefined;
	if (bytes(zone) > 64) return 'too_long';
	if (!TIME_ZONE.test(zone)) return 'invalid_format';
	if (knownZone && !knownZone(zone)) return 'unknown_time_zone';
	return undefined;
}

/**
 * Problems of a clock card by path: 'timeZone', 'hour', 'label', 'zones',
 * 'zones[1].timeZone', 'zones[1].label', and '' for unknown fields.
 */
export function validateClock(
	o: ClockOptions,
	knownZone?: (zone: string) => boolean
): Record<string, string> {
	const p: Record<string, string | undefined> = {};
	const zones = o.zones ?? [];
	p.timeZone = zoneProblem(o.timeZone ?? '', false, knownZone);
	if (zones.length > 0 && (o.timeZone ?? '') !== '') p.timeZone ??= 'invalid_format';
	if (o.hour !== undefined && !['auto', '12', '24'].includes(o.hour)) p.hour = 'invalid_format';
	p.label = text(o.label ?? '', false, 60);
	if (zones.length > 6) p.zones = 'too_many';
	zones.forEach((z, i) => {
		p[`zones[${i}].timeZone`] = zoneProblem(z.timeZone ?? '', true, knownZone);
		p[`zones[${i}].label`] = text(z.label ?? '', false, 60);
		if (Object.keys(z).some((k) => k !== 'timeZone' && k !== 'label')) p[''] = 'unknown_field';
	});
	return compact(p) as Record<string, string>;
}

const COUNTDOWN_KEYS = ['title', 'target', 'timeZone'];

/** Same rule as Go's time.Parse("2006-01-02T15:04"): a real date and time. */
export function targetProblem(target: string): string | undefined {
	if (target === '') return 'required';
	return targetInstant(target, 'UTC') === null ? 'invalid_format' : undefined;
}

export function validateCountdown(
	o: CountdownOptions,
	knownZone?: (zone: string) => boolean
): FieldProblems<'title' | 'target' | 'timeZone' | ''> {
	const p: FieldProblems<'title' | 'target' | 'timeZone' | ''> = {};
	if (Object.keys(o).some((k) => !COUNTDOWN_KEYS.includes(k))) p[''] = 'unknown_field';
	p.title = text(o.title ?? '', false, 60);
	p.target = targetProblem(o.target ?? '');
	p.timeZone = zoneProblem(o.timeZone ?? '', false, knownZone);
	return compact(p);
}

const EMBED_KEYS = ['title', 'url', 'public'];
const EMBED_HOST = /^[A-Za-z0-9.-]+(?::[0-9]{1,5})?$/;

/**
 * The origin of an embed address, or undefined when it is not acceptable:
 * absolute http(s), a plain ASCII host, no user info. Same rules as Go's
 * EmbedOrigin; nothing in the origin can add to a Content-Security-Policy.
 */
export function embedOrigin(url: string): string | undefined {
	if (bytes(url) > 2048 || !isWebURL(url)) return undefined;
	const cut = url.indexOf('://');
	if (cut < 0) return undefined;
	const rest = url.slice(cut + 3);
	const stop = rest.search(/[/?#]/);
	const authority = stop < 0 ? rest : rest.slice(0, stop);
	if (!EMBED_HOST.test(authority)) return undefined;
	return `${url.slice(0, cut)}://${authority}`.toLowerCase();
}

export function validateEmbed(o: EmbedOptions): FieldProblems<'title' | 'url' | ''> {
	const p: FieldProblems<'title' | 'url' | ''> = {};
	if (Object.keys(o).some((k) => !EMBED_KEYS.includes(k))) p[''] = 'unknown_field';
	p.title = text(o.title ?? '', false, 60);
	const url = o.url ?? '';
	if (url === '') p.url = 'required';
	else if (bytes(url) > 2048) p.url = 'too_long';
	else if (embedOrigin(url) === undefined) p.url = 'invalid_url';
	return compact(p);
}

export function validateNote(o: NoteOptions): FieldProblems<'title' | 'text'> {
	return compact({ title: text(o.title ?? '', false, 60), text: text(o.text, true, 2000) });
}

/** Problems of a bookmarks card by path: 'title', 'links' or 'links[2].url'. */
export function validateBookmarks(o: BookmarksOptions): Record<string, string> {
	const p: Record<string, string | undefined> = { title: text(o.title ?? '', false, 60) };
	const links = o.links ?? [];
	if (links.length === 0) p.links = 'required';
	else if (links.length > 20) p.links = 'too_many';
	links.forEach((l, i) => {
		p[`links[${i}].label`] = text(l.label, true, 60);
		p[`links[${i}].url`] = urlProblem(l.url);
		p[`links[${i}].icon`] = iconProblem(l.icon ?? '');
	});
	return compact(p) as Record<string, string>;
}

const SEARCH_KEYS = ['engine', 'url', 'newTab', 'placeholder'];

/**
 * A custom search address: absolute http(s), no user info, at most 500 bytes,
 * the %s slot exactly once and only in the path or the query, so the typed
 * text can never reach the scheme or the host. Same rules as the server.
 */
export function searchUrlProblem(url: string): string | undefined {
	if (url === '') return 'required';
	if (bytes(url) > 500) return 'too_long';
	const m = /^https?:\/\//i.exec(url);
	if (!m || url.split(SEARCH_SLOT).length !== 2) return 'invalid_url';
	const slot = url.indexOf(SEARCH_SLOT);
	const rest = url.slice(m[0].length);
	const stop = rest.search(/[/?#]/);
	const authority = stop < 0 ? rest : rest.slice(0, stop);
	const hash = url.indexOf('#');
	if (
		slot < m[0].length + authority.length ||
		authority.includes('@') ||
		(hash >= 0 && slot > hash) ||
		!isWebURL(url.replace(SEARCH_SLOT, 'x'))
	) {
		return 'invalid_url';
	}
	return undefined;
}

/**
 * Problems of a search card by key: 'engine', 'url', 'placeholder', and '' for options
 * that are not an object of the right shape (unknown field, wrong type).
 */
export function validateSearch(o: SearchOptions): Record<string, string> {
	const raw = o as Record<string, unknown>;
	const p: Record<string, string | undefined> = {};
	if (Object.keys(raw).some((k) => !SEARCH_KEYS.includes(k))) p[''] = 'unknown_field';
	else if (
		(raw.engine !== undefined && typeof raw.engine !== 'string') ||
		(raw.url !== undefined && typeof raw.url !== 'string') ||
		(raw.newTab !== undefined && typeof raw.newTab !== 'boolean') ||
		(raw.placeholder !== undefined && typeof raw.placeholder !== 'string')
	) {
		p[''] = 'invalid_format';
	}
	if (p['']) return p as Record<string, string>;
	const engine = o.engine ?? '';
	if (engine !== '' && engine !== 'custom' && !Object.hasOwn(SEARCH_ENGINES, engine)) {
		p.engine = 'invalid_format';
	}
	if (engine === 'custom') p.url = searchUrlProblem(o.url ?? '');
	else if ((o.url ?? '') !== '') p.url = 'invalid_format';
	p.placeholder = text(o.placeholder ?? '', false, 60);
	return compact(p) as Record<string, string>;
}

export function validateBoard(
	b: { title: string; slug: string },
	otherSlugs: Iterable<string>
): FieldProblems<'title' | 'slug'> {
	const p: FieldProblems<'title' | 'slug'> = { title: text(b.title, true, 100) };
	if (b.slug.length > 40 || !SLUG.test(b.slug)) p.slug = 'invalid_format';
	else if (new Set(otherSlugs).has(b.slug)) p.slug = 'duplicate';
	return compact(p);
}

export function validateSection(s: {
	title: string;
	icon?: string;
}): FieldProblems<'title' | 'icon'> {
	return compact({
		title: text(s.title, false, 100),
		icon: s.icon === undefined || s.icon === '' || isGlyphId(s.icon) ? undefined : 'invalid_format'
	});
}

function compact<T extends Record<string, string | undefined>>(p: T): T {
	for (const k of Object.keys(p)) if (p[k] === undefined) delete p[k];
	return p;
}
