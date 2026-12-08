// Client-side mirror of internal/config/validate.go (ADR 0004), used to give
// inline form errors before saving. The server stays the authority; the
// shared table in testdata/cases.json keeps both sides in sync.
import type { BookmarksOptions, ClockOptions, LinkOptions, NoteOptions } from './types.js';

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
export function validateClock(
	o: ClockOptions,
	knownZone?: (zone: string) => boolean
): FieldProblems<'timeZone' | 'hour' | 'label'> {
	const p: FieldProblems<'timeZone' | 'hour' | 'label'> = {};
	const zone = o.timeZone ?? '';
	if (bytes(zone) > 64) p.timeZone = 'too_long';
	else if (zone !== '' && !TIME_ZONE.test(zone)) p.timeZone = 'invalid_format';
	else if (zone !== '' && knownZone && !knownZone(zone)) p.timeZone = 'unknown_time_zone';
	if (o.hour !== undefined && !['auto', '12', '24'].includes(o.hour)) p.hour = 'invalid_format';
	p.label = text(o.label ?? '', false, 60);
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

export function validateBoard(
	b: { title: string; slug: string },
	otherSlugs: Iterable<string>
): FieldProblems<'title' | 'slug'> {
	const p: FieldProblems<'title' | 'slug'> = { title: text(b.title, true, 100) };
	if (b.slug.length > 40 || !SLUG.test(b.slug)) p.slug = 'invalid_format';
	else if (new Set(otherSlugs).has(b.slug)) p.slug = 'duplicate';
	return compact(p);
}

export function validateSection(s: { title: string }): FieldProblems<'title'> {
	return compact({ title: text(s.title, false, 100) });
}

function compact<T extends Record<string, string | undefined>>(p: T): T {
	for (const k of Object.keys(p)) if (p[k] === undefined) delete p[k];
	return p;
}
