/** The host card types, whose bodies need nothing from the server (ADR 0058). */
const HOST_TYPES = new Set(['link', 'clock', 'countdown', 'embed', 'note', 'bookmarks', 'search']);

/**
 * What the card editor's preview shows (M22j): the card built from the form
 * (`options`), an integration card's last received value with the options being
 * edited (`value`), or, when there is nothing to show yet, the card's picture.
 */
export function previewSource(
	card: { type: string },
	saved: boolean,
	hasValue: boolean
): 'options' | 'value' | 'picture' {
	if (HOST_TYPES.has(card.type)) return 'options';
	return saved && hasValue ? 'value' : 'picture';
}
