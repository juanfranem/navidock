// Client-side mirror of internal/config/validate.go (ADR 0004), used to give
// inline form errors before saving. The server stays the authority; the
// shared table in testdata/cases.json keeps both sides in sync.
import type { LinkOptions } from './types.js';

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

export function validateLink(o: LinkOptions): FieldProblems<'label' | 'url' | 'icon'> {
	const p: FieldProblems<'label' | 'url' | 'icon'> = {};
	p.label = text(o.label, true, 100);
	if (o.url === '') p.url = 'required';
	else if (bytes(o.url) > 2048) p.url = 'too_long';
	else if (!isWebURL(o.url)) p.url = 'invalid_url';
	const icon = o.icon ?? '';
	if (isImageURL(icon)) {
		if (bytes(icon) > 2048) p.icon = 'too_long';
		else if (!isWebURL(icon)) p.icon = 'invalid_url';
	} else if (SCHEME.test(icon)) p.icon = 'invalid_url';
	else if (bytes(icon) > 32) p.icon = 'too_long';
	return compact(p);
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
