// Client-side check of a plugin source, the same rules as Go's
// plugin.ParseSource (ADR 0021 Decision 1; shared cases in
// internal/plugin/testdata/source-cases.json). The server checks again.

const OWNER = /^[A-Za-z0-9][A-Za-z0-9-]{0,38}$/;
const REPO = /^[A-Za-z0-9._-]{1,100}$/;
const HOST = 'github.com/';

/** ASCII-only lower case, like Go's EqualFold on this ASCII prefix. */
function asciiLower(s: string): string {
	return s.replace(/[A-Z]/g, (c) => c.toLowerCase());
}

/**
 * Accepts https://github.com/<owner>/<repo>, github.com/<owner>/<repo> or
 * <owner>/<repo>, each optionally ending in "/" or ".git", and returns the
 * canonical github.com/<owner>/<repo>; null when it is not one.
 */
export function parseSource(s: string): string | null {
	const isURL = s.startsWith('https://');
	let rest = isURL ? s.slice('https://'.length) : s;
	if (rest.length >= HOST.length && asciiLower(rest.slice(0, HOST.length)) === HOST) {
		rest = rest.slice(HOST.length);
	} else if (isURL) {
		return null;
	}
	if (rest.endsWith('/')) rest = rest.slice(0, -1);
	if (rest.endsWith('.git')) rest = rest.slice(0, -'.git'.length);
	const slash = rest.indexOf('/');
	if (slash < 0) return null;
	const owner = rest.slice(0, slash);
	const repo = rest.slice(slash + 1);
	if (!OWNER.test(owner) || !REPO.test(repo) || repo === '.' || repo === '..') return null;
	return HOST + owner + '/' + repo;
}

/** The repository page of a canonical source, or null for anything else. */
export function sourceURL(source: string): string | null {
	const canonical = parseSource(source);
	return canonical ? `https://${canonical}` : null;
}
