import { describe, expect, it } from 'vitest';
import { setSetting } from './settings.js';
import type { ConfigDocument } from './types.js';

const doc = (settings?: ConfigDocument['settings']): ConfigDocument => ({
	version: 4,
	boards: [],
	...(settings && { settings })
});

describe('setSetting', () => {
	it('keeps the other settings', () => {
		const d = doc({ theme: { mode: 'dark' } });
		setSetting(d, 'blockRemoteIcons', true);
		expect(d.settings).toEqual({ theme: { mode: 'dark' }, blockRemoteIcons: true });
	});
	it('removes the key, then the empty object', () => {
		const d = doc({ theme: { mode: 'dark' }, blockRemoteIcons: true });
		setSetting(d, 'theme', undefined);
		expect(d.settings).toEqual({ blockRemoteIcons: true });
		setSetting(d, 'blockRemoteIcons', undefined);
		expect(d).not.toHaveProperty('settings');
	});
});
