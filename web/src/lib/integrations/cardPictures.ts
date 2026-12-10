/**
 * Pictures of the cards for the "Add card" picker (M22h, ADR 0090): the
 * documentation's own files, emitted by Vite as hashed same-origin files.
 * `?no-inline` keeps small ones from becoming data URLs inside the JavaScript.
 * Only the picker (the editor's lazy chunk) imports this module.
 */
const files = import.meta.glob<string>('../../../../docs/images/cards/*.png', {
	query: '?no-inline',
	import: 'default',
	eager: true
});

const byType = new Map(
	Object.entries(files).map(([path, url]) => [
		path.slice(path.lastIndexOf('/') + 1, -'.png'.length),
		url
	])
);

/** The URL of a card type's picture, or undefined when it has none (a plugin's card). */
export function cardPicture(type: string): string | undefined {
	return byType.get(type);
}
