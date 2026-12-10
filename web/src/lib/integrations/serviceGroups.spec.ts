import { describe, expect, it } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import type { Connection } from '#lib/config/types.js';
import { serviceStatus, serviceGroups, orphanConnections } from './serviceGroups.js';

function manifest(id: string, category?: string, withConnection = true): Manifest {
	return {
		id,
		version: '1',
		contract: 1,
		cards: [],
		i18n: {},
		category,
		connection: withConnection
			? {
					labelKey: 'x',
					fields: [],
					insecureTls: false,
					testable: false,
					actionSwitch: false,
					secret: { name: 'k' }
				}
			: undefined
	} as Manifest;
}

const conn = (id: string, integration: string, name: string): Connection => ({
	id,
	integration,
	name,
	options: {}
});

const ms = [
	manifest('sonarr', 'arr'),
	manifest('plex', 'media'),
	manifest('myplugin'),
	manifest('weather', 'info', false),
	manifest('jellyfin', 'media')
];
const label = (m: Manifest) => m.id.toUpperCase();
const conns = [conn('c1', 'plex', 'Living room'), conn('c2', 'plex', 'Attic')];

describe('serviceGroups (M22g)', () => {
	it('groups services with a connection in docs order, plugins under other', () => {
		const got = serviceGroups(ms, conns, '', label);
		expect(got.map((g) => g.category)).toEqual(['media', 'arr', 'other']);
		expect(got[0].services.map((s) => s.manifest.id)).toEqual(['plex', 'jellyfin']);
		expect(got[0].services[0].connections.map((c) => c.id)).toEqual(['c1', 'c2']);
		expect(got[0].services[1].connections).toEqual([]);
	});

	it.each([
		['name', 'PLE', ['plex']],
		['id', ' sonarr ', ['sonarr']],
		['connection name', 'attic', ['plex']],
		['nothing', 'zzz', []]
	])('filters by %s', (_n, q, ids) => {
		const got = serviceGroups(ms, conns, q, label);
		expect(got.flatMap((g) => g.services.map((s) => s.manifest.id))).toEqual(ids);
	});

	it('matches the label as well as the id', () => {
		const got = serviceGroups(ms, conns, 'jelly', (m) => (m.id === 'jellyfin' ? 'Jelly' : m.id));
		expect(got.flatMap((g) => g.services.map((s) => s.manifest.id))).toEqual(['jellyfin']);
	});
});

describe('orphanConnections (M22g)', () => {
	const all = [
		...conns,
		conn('c3', 'gone', 'Old plugin'),
		conn('c4', 'weather', 'No spec')
	];
	it('keeps the connections whose integration has no connection spec in the catalog', () => {
		expect(orphanConnections(ms, all, '').map((c) => c.id)).toEqual(['c3', 'c4']);
	});
	it.each([
		['name', ' OLD ', ['c3']],
		['integration id', 'weath', ['c4']],
		['nothing', 'zzz', []]
	])('filters by %s', (_n, q, ids) => {
		expect(orphanConnections(ms, all, q).map((c) => c.id)).toEqual(ids);
	});
	it('is empty when every connection has its service', () => {
		expect(orphanConnections(ms, conns, '')).toEqual([]);
	});
});

describe('serviceStatus (M22g)', () => {
	const needed = manifest('a').connection!;
	const optional = { ...needed, secret: { ...needed.secret!, optional: true } };
	it.each([
		['no connections', needed, [], 'none'],
		['all fine', needed, ['saved', 'saved'], 'connected'],
		['pending or loading', needed, ['pending', 'loading'], 'connected'],
		['another address', needed, ['saved', 'other'], 'attention'],
		['key removed', needed, ['removing'], 'attention'],
		['unreadable', needed, ['unknown'], 'attention'],
		['key missing', needed, ['none'], 'attention'],
		['optional key missing', optional, ['none'], 'connected']
	] as const)('%s', (_n, spec, states, want) => {
		expect(serviceStatus(spec, [...states])).toBe(want);
	});
});
