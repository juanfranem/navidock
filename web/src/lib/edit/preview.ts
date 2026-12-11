import { isHostType } from '#lib/config/hostTypes.js';
import { iconKind } from '#lib/config/links.js';

/**
 * What the card editor's preview shows (M22j): the card built from the form
 * (`options`), an integration card's last received value with the options being
 * edited (`value`), or, when there is nothing to show yet, the card's picture.
 * An `image` view (a snapshot that refreshes on a timer) never renders live.
 */
export function previewSource(
	card: { type: string; view?: string },
	saved: boolean,
	hasValue: boolean
): 'options' | 'value' | 'picture' {
	if (isHostType(card.type)) return 'options';
	if (card.view === 'image') return 'picture';
	return saved && hasValue ? 'value' : 'picture';
}

const local = (icon: unknown) =>
	typeof icon === 'string' && iconKind(icon) === 'image' ? undefined : icon;

/**
 * The options the preview renders: a remote image icon is dropped (the letter
 * shows instead) so typing a URL never fires a request per keystroke.
 */
export function previewOptions(type: string, options: unknown): unknown {
	const o = options as Record<string, unknown> | null;
	if (!o || typeof o !== 'object') return options;
	if (type === 'link') return { ...o, icon: local(o.icon) };
	if (type === 'bookmarks' && Array.isArray(o.links)) {
		return {
			...o,
			links: o.links.map((l: Record<string, unknown>) => ({ ...l, icon: local(l.icon) }))
		};
	}
	return options;
}
