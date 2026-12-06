// Entry point of the lazily loaded edit-mode chunk (see #lib/config/mode.svelte.ts).
import { configState } from '#lib/config/state.svelte.js';
import { Editor } from './editor.svelte.js';

export { default as EditBoard } from './EditBoard.svelte';

export function createEditor(): Editor {
	if (!configState.doc) throw new Error('config not loaded');
	return new Editor($state.snapshot(configState.doc), configState.etag);
}
