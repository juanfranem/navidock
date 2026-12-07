// Client copy of internal/integration/fields.go (ADR 0015). Both run the
// shared cases in internal/integration/testdata/fields-cases.json, so the form
// shows the same problems the server would return.
import type { Field } from '#lib/api/integrations.js';
import type { Problem } from '#lib/config/types.js';
import { isWebURL } from '#lib/config/validate.js';

const DEFAULT_MAX_LENGTH = 200;
const MAX_URL_LENGTH = 2048;
/** The config id pattern a connection field's value matches (ADR 0023). */
const CONNECTION_ID = /^[A-Za-z0-9_-]{1,32}$/;

type Options = Record<string, unknown>;

function isObject(v: unknown): v is Options {
	return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** Options as an object; absent or null is empty, anything else is not options. */
function decode(raw: unknown): Options | null {
	if (raw === undefined || raw === null) return {};
	return isObject(raw) ? raw : null;
}

/** A key's own value: field keys must never read inherited names like toString. */
const own = (o: Options, key: string): unknown => (Object.hasOwn(o, key) ? o[key] : undefined);

const runes = (s: string) => [...s].length;
const bytes = (s: string) => new TextEncoder().encode(s).length;

/**
 * Whether the host of a URL, as typed, is plain ASCII without escapes: hosts
 * must be typed in punycode (xn--...), so the origin a secret is bound to is
 * the host the server connects to. Read from the raw string, like the Go
 * side: URL() would convert the host to punycode itself.
 */
function asciiHost(s: string): boolean {
	const start = s.indexOf('//');
	if (start < 0) return true;
	let rest = s.slice(start + 2);
	const end = rest.search(/[/?#]/);
	if (end >= 0) rest = rest.slice(0, end);
	rest = rest.slice(rest.lastIndexOf('@') + 1);
	return !/[\u{80}-\u{10ffff}]|%/u.test(rest);
}

function checkString(f: Field, kind: string | undefined, s: string): string | undefined {
	switch (kind) {
		case 'text':
			return runes(s) > (f.maxLength || DEFAULT_MAX_LENGTH) ? 'too_long' : undefined;
		case 'url':
			if (bytes(s) > MAX_URL_LENGTH) return 'too_long';
			if (!asciiHost(s)) return 'non_ascii_host';
			return isWebURL(s) ? undefined : 'invalid_url';
		case 'select':
			return f.choices?.some((c) => c.value === s) ? undefined : 'invalid_format';
	}
	return undefined;
}

/** Checks one value; returns it (undefined when absent or empty and optional) or its problems. */
function checkField(f: Field, v: unknown, path: string): { value?: unknown; problems: Problem[] } {
	const missing = () => ({ problems: f.required ? [{ path, code: 'required' }] : [] });
	const bad = { problems: [{ path, code: 'invalid_format' }] };
	if (v === undefined || v === null) return missing();
	switch (f.type) {
		case 'text':
		case 'url':
		case 'select': {
			if (typeof v !== 'string') return bad;
			if (v.trim() === '') return missing();
			const code = checkString(f, f.type, v);
			return code ? { problems: [{ path, code }] } : { value: v, problems: [] };
		}
		case 'connection':
			if (typeof v !== 'string') return bad;
			if (v.trim() === '') return missing();
			return CONNECTION_ID.test(v) ? { value: v, problems: [] } : bad;
		case 'number': {
			if (typeof v !== 'number' || !Number.isInteger(v) || Math.abs(v) > 2 ** 53) return bad;
			if ((f.min !== undefined && v < f.min) || (f.max !== undefined && v > f.max))
				return { problems: [{ path, code: 'out_of_range' }] };
			return { value: v, problems: [] };
		}
		case 'boolean':
			return typeof v === 'boolean' ? { value: v, problems: [] } : bad;
		case 'list': {
			if (!Array.isArray(v)) return bad;
			if (v.length === 0) return missing();
			if (v.length > (f.maxItems ?? 0)) return { problems: [{ path, code: 'too_many' }] };
			const problems: Problem[] = [];
			const seen = new Set<string>();
			v.forEach((item: unknown, i) => {
				const ip = `${path}[${i}]`;
				if (typeof item !== 'string') problems.push({ path: ip, code: 'invalid_format' });
				else {
					const code =
						item.trim() === ''
							? 'required'
							: (checkString(f, f.items, item) ?? (seen.has(item) ? 'duplicate' : undefined));
					if (code) problems.push({ path: ip, code });
					seen.add(item);
				}
			});
			return problems.length ? { problems } : { value: [...(v as unknown[])], problems: [] };
		}
	}
	return bad;
}

/** Checks a card's options against its fields; problems carry full paths, in field order. */
export function validateOptions(fields: Field[], raw: unknown, path: string): Problem[] {
	const values = decode(raw);
	if (!values) return [{ path, code: 'invalid_format' }];
	const known = new Set(fields.map((f) => f.key));
	if (Object.keys(values).some((k) => !known.has(k))) return [{ path, code: 'unknown_field' }];
	return fields.flatMap((f) => checkField(f, own(values, f.key), `${path}.${f.key}`).problems);
}

/**
 * Valid options in the form the server stores: keys in field order, empty
 * optional values left out. Throws if the options are not valid.
 */
export function canonicalOptions(fields: Field[], raw: unknown): Options {
	const values = decode(raw);
	if (!values) throw new Error('options are not an object');
	const out: Options = {};
	for (const f of fields) {
		const { value, problems } = checkField(f, own(values, f.key), f.key);
		if (problems.length) throw new Error(`option ${problems[0].path}: ${problems[0].code}`);
		if (value !== undefined) out[f.key] = value;
	}
	return out;
}

/** Starting options for a new card: each field's default, when it has one. */
export function defaultOptions(fields: Field[]): Options {
	const out: Options = {};
	// A JSON copy: defaults may be reactive proxies, which structuredClone refuses.
	for (const f of fields)
		if (f.default !== undefined) out[f.key] = JSON.parse(JSON.stringify(f.default)) as unknown;
	return out;
}
