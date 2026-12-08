import { editMode } from '#lib/config/mode.svelte.js';
import { configState } from '#lib/config/state.svelte.js';

/**
 * Whether images from other sites must not be loaded (ADR 0008): the
 * dashboard setting, or the draft's while editing (a live preview). The
 * page's CSP may block remote images until a reload (ADR 0011), so they are
 * not tried then either. Reactive when read inside `$derived`. Used by link
 * icons and list thumbnails (M7e).
 */
export function remoteImagesBlocked(): boolean {
	return (
		(editMode.editor?.draft ?? configState.doc)?.settings?.blockRemoteIcons === true ||
		!configState.remoteImagesAllowed
	);
}
