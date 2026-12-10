// What the embedded-page card puts on its iframe (M20d, ADR 0084, #179 = A).
import { embedOrigin } from '#lib/config/validate.js';

/**
 * The sandbox of every embedded page. Scripts and the page's own origin make
 * logins work; there is no top navigation, modals, downloads or pointer lock.
 */
export const EMBED_SANDBOX = 'allow-scripts allow-same-origin allow-forms allow-popups';

/** The page learns nothing about where NaviDock is. */
export const EMBED_REFERRER_POLICY = 'no-referrer';

/**
 * The address to put in `src`, or null: only the addresses the server accepts
 * (absolute http(s), no user info) are ever framed, never javascript: or data:.
 */
export function embedSrc(url: string | undefined): string | null {
	return url && embedOrigin(url) !== undefined ? url : null;
}

interface DocWithCards {
	boards?: { sections?: { cards?: { type: string; options: unknown }[] }[] }[];
}

/** The origins of the embed cards of a document. */
export function embedOrigins(doc: DocWithCards): Set<string> {
	const out = new Set<string>();
	for (const b of doc.boards ?? [])
		for (const s of b.sections ?? [])
			for (const c of s.cards ?? []) {
				if (c.type !== 'embed') continue;
				const origin = embedOrigin((c.options as { url?: string }).url ?? '');
				if (origin) out.add(origin);
			}
	return out;
}

/**
 * Whether `after` frames an origin that `before` did not. The page's
 * Content-Security-Policy was set when it loaded, so a new origin is blocked
 * until the page is loaded again (ADR 0084).
 */
export function framesAdded(before: DocWithCards, after: DocWithCards): boolean {
	const known = embedOrigins(before);
	return [...embedOrigins(after)].some((o) => !known.has(o));
}
