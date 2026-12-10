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

const withEmbeds = (...urls: string[]) => ({
	ok: true as const,
	doc: {
		version: 6,
		boards: [
			{
				id: 'b',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 's',
						title: '',
						span: 1,
						cards: urls.map((url, i) => ({
							id: `c${i}`,
							type: 'embed',
							w: 2,
							h: 2,
							options: { url }
						}))
					}
				]
			}
		]
	} as unknown as ConfigDocument,
	raw: '{}',
	etag: '"x"',
	redacted: false
});

describe('configState.needsReload for embed origins (ADR 0084)', () => {
	it('is set when a new origin appears after the page loaded, and not for known ones', () => {
		configState.reset();
		configState.accept(withEmbeds('https://a.lan/x'));
		expect(configState.needsReload).toBe(false); // the page policy came with this config
		configState.accept(withEmbeds('https://a.lan/y', 'https://a.lan:1/'));
		expect(configState.needsReload).toBe(true);
	});

	it('is set when the first config came after a refused read (sign-in without reload)', () => {
		configState.reset();
		configState.pageSawNoAccess();
		configState.accept(withEmbeds('https://private.lan/'));
		expect(configState.needsReload).toBe(true);
	});

	it('is not set when a first config without embeds follows a refused read', () => {
		configState.reset();
		configState.pageSawNoAccess();
		configState.accept(withEmbeds());
		expect(configState.needsReload).toBe(false);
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
