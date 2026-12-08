import { describe, expect, it } from 'vitest';
import { editMode, startEditing } from './mode.svelte.js';
import { configState } from './state.svelte.js';
import type { ConfigDocument } from './types.js';

const result = (settings?: ConfigDocument['settings'], redacted = false) => ({
	ok: true as const,
	doc: { version: 6, boards: [], ...(settings && { settings }) },
	raw: '{}',
	etag: '"x"',
	redacted
});

describe('configState.needsReload', () => {
	it('is set only when the remote icons setting changes after the first load', () => {
		configState.accept(result({ blockRemoteIcons: true }));
		expect(configState.needsReload).toBe(false);
		expect(configState.remoteImagesAllowed).toBe(false);
		configState.accept(result({ blockRemoteIcons: true, customCss: 'a{}' }));
		expect(configState.needsReload).toBe(false);
		configState.accept(result());
		expect(configState.needsReload).toBe(true);
		// Fixed until the reload: the page still has the strict policy.
		expect(configState.remoteImagesAllowed).toBe(false);
	});
});

describe('the guest copy (ADR 0049)', () => {
	it('is remembered and never opens the editor', async () => {
		configState.accept(result(undefined, true));
		expect(configState.redacted).toBe(true);
		await startEditing();
		expect(editMode.editor).toBeNull();
		expect(editMode.loading).toBe(false);
		configState.accept(result());
		expect(configState.redacted).toBe(false);
	});
});
