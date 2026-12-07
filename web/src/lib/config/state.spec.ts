import { describe, expect, it } from 'vitest';
import { configState } from './state.svelte.js';
import type { ConfigDocument } from './types.js';

const result = (settings?: ConfigDocument['settings']) => ({
	ok: true as const,
	doc: { version: 6, boards: [], ...(settings && { settings }) },
	raw: '{}',
	etag: '"x"'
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
