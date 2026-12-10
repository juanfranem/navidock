import { describe, expect, it } from 'vitest';
import { logoKind } from './logoKind.js';

describe('logoKind', () => {
	const cases: [string, { id: string; category?: string; name: string }, unknown][] = [
		['logo', { id: 'jellyfin', category: 'media', name: 'Jellyfin' }, { kind: 'logo' }],
		[
			'glyph',
			{ id: 'speedtest', category: 'network', name: 'Speedtest' },
			{ kind: 'glyph', glyph: 'network' }
		],
		['letter', { id: 'rss', name: 'rss feed' }, { kind: 'letter', letter: 'R' }],
		[
			'unknown category',
			{ id: 'x', category: 'nope', name: 'élan' },
			{ kind: 'letter', letter: 'É' }
		],
		['empty name', { id: 'x', name: '' }, { kind: 'letter', letter: '?' }]
	];
	it.each(cases)('%s', (_n, m, want) => {
		const got = logoKind(m);
		expect(got).toMatchObject(want as object);
	});
});
