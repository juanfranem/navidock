// Client-side link helpers. The server already rejects non-http(s) URLs
// (internal/config); these are defence in depth and shared with M1c forms.

/** Returns url only if it is an absolute http/https URL with a host. */
export function safeHref(url: string): string | undefined {
	try {
		const u = new URL(url);
		return (u.protocol === 'http:' || u.protocol === 'https:') && u.host !== '' ? url : undefined;
	} catch {
		return undefined;
	}
}

export type IconKind = 'image' | 'text' | 'letter';

const IMAGE_PREFIX = /^https?:\/\//i;
const ANY_SCHEME = /^[a-z][a-z0-9+.-]*:/i;

/**
 * How to show a link card icon: an image when it starts with http(s)://
 * (any case, same rule as config.IsImageURL in Go), short text such as an
 * emoji, or the label's first letter when empty or unusable. With
 * blockRemote (the dashboard setting, M1e) images also become the letter,
 * so no request leaves for the icon's site.
 */
export function iconKind(icon: string | undefined, blockRemote = false): IconKind {
	if (!icon) return 'letter';
	if (IMAGE_PREFIX.test(icon)) return blockRemote ? 'letter' : 'image';
	if (ANY_SCHEME.test(icon)) return 'letter';
	return 'text';
}
