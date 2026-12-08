// Tiny, always-loaded switch for edit mode. The editor itself (forms, drag &
// drop, validation) lives in #lib/edit and is fetched with import() only when
// the user clicks "Edit", so the view-only page never downloads it.
import type { Component } from 'svelte';
import type { Editor } from '#lib/edit/editor.svelte.js';
import { configState } from './state.svelte.js';

export const editMode = $state<{
	editor: Editor | null;
	View: Component<{ slug: string | undefined }> | null;
	loading: boolean;
	/** The editor code could not be downloaded (e.g. an old tab after an upgrade). */
	failed: boolean;
	/**
	 * Set by startEditing({ connection }): the editor opens the Connections
	 * dialog at once, on that connection's form when it exists. Cleared by it.
	 */
	openConnections: string | null;
}>({ editor: null, View: null, loading: false, failed: false, openConnections: null });

export async function startEditing(opts: { connection?: string } = {}): Promise<void> {
	// Never from the guest copy (ADR 0049): it lacks connection URLs and options.
	if (editMode.editor || editMode.loading || configState.redacted) return;
	editMode.openConnections = opts.connection ?? null;
	editMode.loading = true;
	editMode.failed = false;
	try {
		const m = await import('#lib/edit/index.svelte.js');
		editMode.editor = m.createEditor();
		editMode.View = m.EditBoard;
	} catch {
		editMode.failed = true;
	} finally {
		editMode.loading = false;
	}
}

export function stopEditing(): void {
	editMode.editor = null;
	editMode.View = null;
}
