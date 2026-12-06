// Tiny, always-loaded switch for edit mode. The editor itself (forms, drag &
// drop, validation) lives in #lib/edit and is fetched with import() only when
// the user clicks "Edit", so the view-only page never downloads it.
import type { Component } from 'svelte';
import type { Editor } from '#lib/edit/editor.svelte.js';

export const editMode = $state<{
	editor: Editor | null;
	View: Component<{ slug: string | undefined }> | null;
	loading: boolean;
}>({ editor: null, View: null, loading: false });

export async function startEditing(): Promise<void> {
	if (editMode.editor || editMode.loading) return;
	editMode.loading = true;
	try {
		const m = await import('#lib/edit/index.svelte.js');
		editMode.editor = m.createEditor();
		editMode.View = m.EditBoard;
	} finally {
		editMode.loading = false;
	}
}

export function stopEditing(): void {
	editMode.editor = null;
	editMode.View = null;
}
