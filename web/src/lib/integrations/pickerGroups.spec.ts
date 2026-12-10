import { describe, expect, it } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import type { CardEntry } from './catalog.svelte.js';
import { GROUP_ORDER, groupEntries, pickerServices } from './pickerGroups.js';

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

describe('pickerServices (M22h)', () => {
	const name = (m: Manifest) => ({ openmeteo: 'Open-Meteo', plex: 'Plex' })[m.id] ?? m.id;
	const title = (e: CardEntry) => label(e);

	it('groups the services by category in docs order, each with its card types', () => {
		const got = pickerServices(all, '', name, title);
		expect(got.map((g) => g.category)).toEqual(['media', 'arr', 'info', 'other']);
		const info = got[2].services;
		expect(info).toHaveLength(1);
		expect(info[0].name).toBe('Open-Meteo');
		expect(info[0].manifest.id).toBe('openmeteo');
		expect(info[0].entries.map((e) => e.spec.type)).toEqual([
			'openmeteo.forecast',
			'openmeteo.air-quality'
		]);
		expect(got[3].services.map((s) => s.manifest.id)).toEqual(['myplugin', 'odd']);
	});

	it.each([
		['  PLEX ', ['plex']],
		['open-meteo', ['openmeteo']],
		['openmeteo', ['openmeteo']],
		['AIR-QUALITY card', ['openmeteo']],
		['sonarr', ['sonarr']],
		['zzz', []]
	])('keeps the services whose name, id or card title matches: %j', (q, ids) => {
		const got = pickerServices(all, q, name, title);
		expect(got.flatMap((g) => g.services.map((s) => s.manifest.id))).toEqual(ids);
	});

	it('keeps all the cards of a service found by its name', () => {
		const got = pickerServices(all, 'open-meteo', name, title);
		expect(got[0].services[0].entries).toHaveLength(2);
	});
});
