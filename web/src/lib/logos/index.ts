/**
 * Service logos (M22d, ADR 0087): files vendored from Dashboard Icons
 * (Apache-2.0, see ./LICENSE and ./SOURCE.md), emitted by Vite as hashed files.
 * `?no-inline` keeps small ones from becoming data URLs inside the JavaScript.
 */
const files = import.meta.glob<string>('./svg/*.svg', {
	query: '?no-inline',
	import: 'default',
	eager: true
});

const byId = new Map(
	Object.entries(files).map(([path, url]) => [path.slice('./svg/'.length, -'.svg'.length), url])
);

/** The URL of an integration's logo, or undefined when it has none. */
export function logoUrl(integrationId: string): string | undefined {
	return byId.get(integrationId);
}
