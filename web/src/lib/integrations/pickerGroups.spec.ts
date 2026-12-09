import { describe, expect, it } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import type { CardEntry } from './catalog.svelte.js';
import { GROUP_ORDER, groupEntries } from './pickerGroups.js';

function entry(id: string, type: string, category?: string): CardEntry {
	const manifest = { id, version: '1', contract: 1, cards: [], i18n: {}, category } as Manifest;
	return {
		manifest,
		spec: { type, labelKey: type, fields: [], view: 'list', stat: false, ttlSec: 1, w: 1, h: 1 }
	};
}

const label = (e: CardEntry) => e.spec.type.split('.')[1].toUpperCase() + ' card';

const all = [
	entry('openmeteo', 'openmeteo.forecast', 'info'),
	entry('openmeteo', 'openmeteo.air-quality', 'info'),
	entry('plex', 'plex.sessions', 'media'),
	entry('sonarr', 'sonarr.queue', 'arr'),
	entry('myplugin', 'myplugin.thing'),
	entry('odd', 'odd.x', 'nonsense')
];

describe('groupEntries (M16c)', () => {
	it('orders groups like the docs, with other last, and drops empty ones', () => {
		expect(GROUP_ORDER).toEqual([
			'media',
			'arr',
			'downloads',
			'network',
			'server',
			'monitoring',
			'home',
			'apps',
			'info',
			'other'
		]);
		const got = groupEntries(all, '', label);
		expect(got.map((g) => g.category)).toEqual(['media', 'arr', 'info', 'other']);
		expect(got[3].entries.map((e) => e.spec.type)).toEqual(['myplugin.thing', 'odd.x']);
	});

	it.each([
		['  FORECAST ', ['info']],
		['plex.sess', ['media']],
		['sonarr', ['arr']],
		['thing card', ['other']],
		['zzz', []]
	])('filters by title, type or integration id: %j', (q, cats) => {
		expect(groupEntries(all, q, label).map((g) => g.category)).toEqual(cats);
	});
});
