import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import en from '#lib/i18n/en.json';
import es from '#lib/i18n/es.json';
import {
	actionErrorKey,
	CONDITIONS,
	ERROR_CODES,
	cardImageURL,
	isRemoteImageURL,
	listImage,
	readImage,
	LEVELS,
	STATES,
	condition,
	conditionKey,
	errorKey,
	errorMessageKey,
	errorParams,
	permissionName,
	splitPermission,
	failureCurrent,
	levelKey,
	listTitle,
	percent,
	pluginId,
	readForecast,
	readList,
	posterKeys,
	readPosters,
	readProgress,
	cardImageTarget,
	relativeTime,
	styledTime,
	stateKey,
	weekday
} from './views.js';

describe('readList', () => {
	it('keeps known fields and items with a title', () => {
		expect(
			readList({
				items: [
					{ title: 'A', url: 'https://a.lan', source: 'S', time: 't', summary: 'x', extra: 1 },
					{ title: '' },
					{ url: 'https://b.lan' },
					'junk',
					{ title: 'B', url: 5 }
				]
			})
		).toEqual([
			{ title: 'A', url: 'https://a.lan', source: 'S', time: 't', summary: 'x' },
			{ title: 'B' }
		]);
	});

	it('returns null for other shapes', () => {
		expect(readList(null)).toBeNull();
		expect(readList({ items: 'x' })).toBeNull();
		expect(readList([])).toBeNull();
	});
});

// The same file the Go tests run (internal/integration/value_test.go).
const listCases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/list-cases.json', import.meta.url),
		'utf8'
	)
) as ProgressCase[];

describe('listTitle', () => {
	const manifest = {
		id: 'frigate',
		version: '1.0.0',
		contract: 1,
		cards: [],
		i18n: { en: { 'label.person': 'Person' }, es: { 'label.person': 'Persona' } }
	};
	it('translates a titleKey in the locale, else falls back to the title', () => {
		expect(listTitle({ title: 'person', titleKey: 'label.person' }, manifest, 'es')).toBe(
			'Persona'
		);
		expect(listTitle({ title: 'person', titleKey: 'label.person' }, manifest, 'fr')).toBe('Person');
		expect(listTitle({ title: 'zebra' }, manifest, 'es')).toBe('zebra');
		expect(listTitle({ title: 'person', titleKey: 'label.person' }, undefined, 'es')).toBe(
			'person'
		);
	});
	it('translates a progress titleKey in the locale, else falls back to the title', () => {
		const row = { title: 'qBittorrent', titleKey: 'label.person' };
		expect(listTitle(row, manifest, 'es')).toBe('Persona');
		expect(listTitle(row, manifest, 'en')).toBe('Person');
		expect(listTitle({ title: 'qBittorrent' }, manifest, 'es')).toBe('qBittorrent');
	});
	it('drops a titleKey without a known check', () => {
		expect(readList({ items: [{ title: 'person', titleKey: 'label.person' }] })).toEqual([
			{ title: 'person' }
		]);
	});
});

describe('readList (shared cases)', () => {
	it('has cases', () => {
		expect(listCases.length).toBeGreaterThan(5);
	});

	for (const c of listCases) {
		it(c.name, () => {
			const want = c.read !== undefined ? c.read : (c.want?.items ?? null);
			const keys = new Set(c.keys ?? []);
			expect(
				readList(c.data, (k) => keys.has(k), { remoteImages: c.remoteImages === true })
			).toEqual(want);
		});
	}

	it('has a text for every level', () => {
		for (const l of LEVELS) {
			expect(Object.hasOwn(en, levelKey(l))).toBe(true);
			expect(Object.hasOwn(es, levelKey(l))).toBe(true);
		}
	});
});

// The same file the Go tests run (internal/integration/value_test.go).
const imageCases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/image-cases.json', import.meta.url),
		'utf8'
	)
) as { name: string; data: unknown; want: unknown; read?: unknown }[];

describe('readImage (shared cases)', () => {
	it('has cases', () => {
		expect(imageCases.length).toBeGreaterThan(5);
	});
	for (const c of imageCases) {
		it(c.name, () => {
			expect(readImage(c.data)).toEqual(c.read !== undefined ? c.read : c.want);
		});
	}
});

describe('card images (ADR 0047)', () => {
	it('builds the same-origin route of a card', () => {
		expect(cardImageURL('c1', 'front_door')).toBe('/api/cards/c1/image?target=front_door');
		expect(cardImageURL('a/b?c', '1.5-x', 3)).toBe('/api/cards/a%2Fb%3Fc/image?target=1.5-x&v=3');
	});
	it('turns a reference into the card route and keeps a thumbnail remote', () => {
		expect(listImage('card-image:1.5-abc', 'c1')).toEqual({
			src: '/api/cards/c1/image?target=1.5-abc',
			remote: false
		});
		const yt = 'https://i.ytimg.com/vi/vidA0000001/mqdefault.jpg';
		expect(listImage(yt, 'c1')).toEqual({ src: yt, remote: true });
		for (const bad of [
			undefined,
			'',
			'card-image:..',
			'/api/cards/c1/image?target=x',
			'http://x.example/a.jpg',
			'https://203.0.113.7/a.jpg',
			'https://localhost/a.jpg'
		])
			expect(listImage(bad, 'c1')).toBeUndefined();
	});
	it('keeps a remote https image remote', () => {
		const src = 'https://img.example.com/a.jpg';
		expect(listImage(src, 'c1')).toEqual({ src, remote: true });
	});
});

describe('isRemoteImageURL (ADR 0067)', () => {
	const yes = [
		'https://img.example.com/a/b.jpg',
		'https://img.example.com/a.jpg?w=96&h=54',
		'https://img.example.com',
		'https://img.example.com?x=1',
		'https://img.example.com:443/a.jpg',
		'https://xn--bcher-kva.example.org/a.jpg',
		'https://IMG.Example.COM/a.jpg',
		'https://img.example.com/a@b.jpg',
		'https://img.mylan.com/a.jpg',
		'https://lan.example.com/a.jpg',
		'https://img.arpa/a.jpg',
		'https://img.example.com/' + 'a'.repeat(2048 - 'https://img.example.com/'.length)
	];
	const no = [
		'',
		'http://img.example.com/a.jpg',
		'HTTPS://img.example.com/a.jpg',
		'//img.example.com/a.jpg',
		'/a.jpg',
		'javascript:alert(1)',
		'data:image/png;base64,AAAA',
		'https://203.0.113.7/a.jpg',
		'https://127.1/a.jpg',
		'https://2130706433/a.jpg',
		'https://0x7f.0.0.1/a.jpg',
		'https://1.2.3.4.5/a.jpg',
		'https://[2001:db8::1]/a.jpg',
		'https://[::1]/a.jpg',
		'https://[::1]:443/a.jpg',
		'https://localhost/a.jpg',
		'https://localhost./a.jpg',
		'https://foo.localhost/a.jpg',
		'https://FOO.LOCALHOST/a.jpg',
		'https://nas/a.jpg',
		'https://nas.local/a.jpg',
		'https://nas.lan/a.jpg',
		'https://img.corp.internal/a.jpg',
		'https://nas.home.arpa/a.jpg',
		'https://img.foo.test/a.jpg',
		'https://img.invalid/a.jpg',
		'https://img.foo.example/a.jpg',
		'https://nas.localdomain/a.jpg',
		'https://NAS.LAN/a.jpg',
		'https://img.example.com./a.jpg',
		'https://img..example.com/a.jpg',
		'https://.example.com/a.jpg',
		'https://-a.example.com/a.jpg',
		'https://img.example.com:8443/a.jpg',
		'https://img.example.com:80/a.jpg',
		'https://img.example.com:/a.jpg',
		'https://user@img.example.com/a.jpg',
		'https://user:pw@img.example.com/a.jpg',
		'https://img.example.com@evil.example/a.jpg',
		'https://img.example.com/a.jpg#x',
		'https://img.example.com/a.jpg#',
		'https://img.example.com/a b.jpg',
		'https://img.example.com/a\tb.jpg',
		'https://img.example.com/a\n.jpg',
		'https://img.example.com/a\u0000.jpg',
		'https://img.example.com\\@evil.example/a.jpg',
		'https://img.example.com/ñ.jpg',
		'https://bücher.example/a.jpg',
		'https://img%2eexample.com/a.jpg',
		'https://img.example.123/a.jpg',
		'https://img.example.com/' + 'a'.repeat(2049 - 'https://img.example.com/'.length)
	];
	it.each(yes)('accepts %s', (s) => expect(isRemoteImageURL(s)).toBe(true));
	it.each(no)('refuses %j', (s) => expect(isRemoteImageURL(s)).toBe(false));
});

describe('readForecast', () => {
	it('reads place and days', () => {
		expect(
			readForecast({
				place: 'Madrid',
				issuedAt: '2026-01-01T00:00:00Z',
				days: [
					{ date: '2026-01-01', condition: 'rain', min: -2, max: 9, precipProb: 80 },
					{ date: '2026-01-02', condition: 'odd', min: 1, max: 2 },
					{ date: '2026-01-03', condition: 'clear', min: 'x', max: 2 }
				]
			})
		).toEqual({
			place: 'Madrid',
			issuedAt: '2026-01-01T00:00:00Z',
			days: [
				{ date: '2026-01-01', condition: 'rain', min: -2, max: 9, precipProb: 80 },
				{ date: '2026-01-02', condition: 'unknown', min: 1, max: 2 }
			]
		});
	});

	it('returns null for other shapes', () => {
		expect(readForecast({ place: 'x' })).toBeNull();
		expect(readForecast(undefined)).toBeNull();
	});
});

interface ProgressCase {
	name: string;
	data: unknown;
	want: { items: unknown[] } | null;
	read?: unknown[] | null;
	keys?: string[];
	remoteImages?: boolean;
}

// The same file the Go tests run (internal/integration/value_test.go).
const progressCases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/progress-cases.json', import.meta.url),
		'utf8'
	)
) as ProgressCase[];

describe('readProgress (shared cases)', () => {
	it('has cases', () => {
		expect(progressCases.length).toBeGreaterThan(10);
	});

	for (const c of progressCases) {
		it(c.name, () => {
			const want = c.read !== undefined ? c.read : (c.want?.items ?? null);
			const keys = new Set(c.keys ?? []);
			expect(readProgress(c.data, (k) => keys.has(k))).toEqual(want);
		});
	}

	it('keeps at most 50 items', () => {
		const items = Array.from({ length: 60 }, (_, i) => ({ title: `T${i}` }));
		expect(readProgress({ items })).toHaveLength(50);
	});

	it('has a text for every state', () => {
		for (const s of STATES) {
			expect(Object.hasOwn(en, stateKey(s))).toBe(true);
			expect(Object.hasOwn(es, stateKey(s))).toBe(true);
		}
	});
});

// The same file the Go tests run (internal/integration/value_test.go).
const posterCases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/posters-cases.json', import.meta.url),
		'utf8'
	)
) as ProgressCase[];

describe('readPosters (shared cases)', () => {
	it('has cases', () => {
		expect(posterCases.length).toBeGreaterThan(10);
	});

	for (const c of posterCases) {
		it(c.name, () => {
			const want = c.read !== undefined ? c.read : (c.want?.items ?? null);
			expect(readPosters(c.data)).toEqual(want);
		});
	}

	it('keeps at most 24 items', () => {
		const items = Array.from({ length: 30 }, (_, i) => ({ title: `T${i}` }));
		expect(readPosters({ items })).toHaveLength(24);
	});

	it('keys tiles by cover, then by title, with unique keys', () => {
		const items = [
			{ title: 'Harbor Lights', image: 'card-image:aa' },
			{ title: 'Dune', image: 'card-image:bb' },
			{ title: 'Harbor Lights', image: 'card-image:aa' },
			{ title: 'Note' },
			{ title: 'Note' }
		];
		const keys = posterKeys(items);
		expect(new Set(keys).size).toBe(items.length);
		// A reorder keeps the key of every cover.
		const reordered = posterKeys([items[1], items[0], items[2]]);
		expect(reordered[0]).toBe(keys[1]);
		expect(reordered[1]).toBe(keys[0]);
		expect(reordered[2]).toBe(keys[2]);
	});

	it('reads the target of a card image reference only', () => {
		expect(cardImageTarget('card-image:ab12')).toBe('ab12');
		expect(cardImageTarget('https://x.example/a.jpg')).toBeUndefined();
		expect(cardImageTarget(undefined)).toBeUndefined();
	});
});

describe('conditions and errors', () => {
	it('has a text for every condition and error code', () => {
		for (const c of CONDITIONS) expect(Object.hasOwn(en, conditionKey(c))).toBe(true);
		for (const c of ERROR_CODES) expect(Object.hasOwn(en, errorKey(c))).toBe(true);
		expect(Object.hasOwn(en, errorKey('nope'))).toBe(true);
	});

	it('maps unknown values to the fallbacks', () => {
		expect(condition('lava')).toBe('unknown');
		expect(condition(undefined)).toBe('unknown');
		expect(errorKey('nope')).toBe('integration.error.unknown');
		expect(errorKey('upstream_status')).toBe('integration.error.upstream_status');
	});

	it('has a text for every card action error', () => {
		for (const c of [
			'rate_limited',
			'action_not_allowed',
			'actions_disabled',
			'login_required',
			'unauthenticated'
		]) {
			expect(actionErrorKey(c)).toBe(`actions.error.${c}`);
			expect(Object.hasOwn(en, actionErrorKey(c)) && Object.hasOwn(es, actionErrorKey(c))).toBe(
				true
			);
		}
		expect(actionErrorKey('upstream_unauthorized')).toBe('integration.error.upstream_unauthorized');
		expect(actionErrorKey('nope')).toBe('integration.error.unknown');
	});

	it('names the missing permission (ADR 0066)', () => {
		expect(errorKey('missing_permission')).toBe('integration.error.missing_permission');
		for (const d of [en, es]) {
			expect(d['integration.error.missing_permission']).toContain('{permission}');
			expect(d['integration.error.missing_permission_unnamed']).toBeTruthy();
			expect(d['integration.error.missing_permission_unnamed']).not.toContain('{permission}');
		}
		const err = (permission?: string) => ({ code: 'missing_permission', at: '', permission });
		expect(permissionName(err('SHARE:READ_ANY'))).toBe('SHARE:READ_ANY');
		expect(permissionName(err('Sys.Audit'))).toBe('Sys.Audit');
		expect(permissionName(err('Dashboard: View'))).toBe('Dashboard: View');
		expect(permissionName(err('<b>x</b>'))).toBe('');
		expect(permissionName(err('1A'))).toBe('');
		expect(permissionName(err('A' + 'B'.repeat(64)))).toBe('');
		expect(permissionName(err('A' + 'B'.repeat(63)))).toHaveLength(64);
		expect(permissionName(err())).toBe('');
		expect(permissionName({ code: 'upstream_unauthorized', at: '', permission: 'A:B' })).toBe('');
		expect(errorMessageKey(err('A:B'))).toBe('integration.error.missing_permission');
		expect(errorMessageKey(err('<b>'))).toBe('integration.error.missing_permission_unnamed');
		expect(errorMessageKey(err())).toBe('integration.error.missing_permission_unnamed');
		expect(errorMessageKey({ code: 'upstream_status', at: '' })).toBe(
			'integration.error.upstream_status'
		);
		expect(errorParams(err('A:B'), 'unraid.shares')).toEqual({
			status: '',
			id: 'unraid',
			permission: 'A:B'
		});
	});

	it('splits a message around the permission name', () => {
		expect(splitPermission('The key is missing the permission ')).toEqual([
			'The key is missing the permission ',
			''
		]);
		expect(splitPermission('Falta  aquí')).toEqual(['Falta ', ' aquí']);
		expect(splitPermission('no mark')).toEqual(['no mark', '']);
	});

	it('translates the states of plugin cards', () => {
		expect(errorKey('not_installed')).toBe('integration.error.not_installed');
		expect(errorKey('plugin_error')).toBe('integration.error.plugin_error');
		expect(errorKey('invalid_options')).toBe('integration.error.invalid_options');
		expect(en['integration.error.not_installed']).toContain('{id}');
		expect(en['integration.error.invalid_options']).toContain('Edit this card');
		expect(errorParams({ code: 'not_installed', at: '' }, 'news.feed')).toEqual({
			status: '',
			id: 'news',
			permission: ''
		});
		expect(errorParams({ code: 'upstream_status', status: 502, at: '' }, 'x')).toEqual({
			status: 502,
			id: 'x',
			permission: ''
		});
	});
});

describe('pluginId', () => {
	it('reads the id of "<id>.<name>" card types (ADR 0014 patterns)', () => {
		expect(pluginId('news.feed')).toBe('news');
		expect(pluginId('my-plugin.card-2')).toBe('my-plugin');
		for (const t of ['link', 'News.feed', 'n.feed', 'news.', 'news.feed.x', '.feed', 'news.Feed'])
			expect(pluginId(t), t).toBeNull();
	});
});

describe('relativeTime', () => {
	const now = Date.parse('2026-01-01T12:00:00Z');
	it.each([
		['2026-01-01T11:55:00Z', 'en', '5 minutes ago'],
		['2026-01-01T09:00:00Z', 'en', '3 hours ago'],
		['2025-12-30T12:00:00Z', 'en', '2 days ago'],
		['2026-01-01T11:59:50Z', 'en', 'this minute'],
		['2026-01-01T11:00:00Z', 'es', 'hace 1 hora'],
		['nope', 'en', '']
	])('%s in %s', (iso, loc, want) => {
		expect(relativeTime(iso, now, loc)).toBe(want);
	});
});

describe('styledTime', () => {
	const now = Date.parse('2026-01-14T12:00:00Z'); // Wednesday
	const norm = (s: string) => s.replace(/\s/g, ' '); // \s covers the no-break spaces
	it.each([
		['dayTime', '2026-01-14T18:30:00Z', 'en', 'Europe/Madrid', 'Today, 7:30 PM'],
		['dayTime', '2026-01-14T18:30:00Z', 'es', 'Europe/Madrid', 'Hoy, 19:30'],
		['dayTime', '2026-01-14T23:30:00Z', 'en', 'Europe/Madrid', 'Tomorrow, 12:30 AM'],
		['dayTime', '2026-01-17T18:30:00Z', 'en', 'Europe/Madrid', 'Sat, Jan 17, 7:30 PM'],
		['dayTime', '2026-01-17T18:30:00Z', 'en', 'America/New_York', 'Sat, Jan 17, 1:30 PM'],
		['day', '2026-01-15T00:00:00Z', 'en', 'Europe/Madrid', 'Tomorrow'],
		['day', '2026-01-14T00:00:00Z', 'en', 'America/New_York', 'Today'],
		['day', '2026-01-15T00:00:00Z', 'es', 'America/New_York', 'Mañana'],
		['day', '2026-01-17T00:00:00Z', 'en', 'America/New_York', 'Sat, Jan 17'],
		['day', '2026-01-17T00:00:00Z', 'en', 'Asia/Tokyo', 'Sat, Jan 17'],
		['day', 'nope', 'en', 'Asia/Tokyo', '']
	] as const)('%s %s in %s (%s)', (style, iso, loc, zone, want) => {
		expect(norm(styledTime(iso, style, now, loc, zone))).toBe(want);
	});
});

describe('percent', () => {
	it('formats in the locale', () => {
		expect(percent(42, 'en')).toBe('42%');
		expect(percent(42, 'es').replace(/\s/g, ' ')).toBe('42 %'); // a no-break space
		expect(percent(0, 'en')).toBe('0%');
	});
});

describe('weekday', () => {
	it('names the calendar day in any time zone', () => {
		expect(weekday('2026-01-01', 'en')).toBe('Thu');
		expect(weekday('bad', 'en')).toBe('bad');
	});
});

describe('failureCurrent', () => {
	it('keeps an action error while polls serve the same value', () => {
		const at = '2026-12-07T10:00:00Z';
		// A poll rebuilds the result object but keeps fetchedAt.
		expect(failureCurrent(at, { fetchedAt: at })).toBe(true);
		expect(failureCurrent(at, { ...{ fetchedAt: at } })).toBe(true);
		expect(failureCurrent(null, undefined)).toBe(true);
	});

	it('drops it once the value is fetched again', () => {
		expect(failureCurrent('2026-12-07T10:00:00Z', { fetchedAt: '2026-12-07T10:00:15Z' })).toBe(
			false
		);
		expect(failureCurrent(null, { fetchedAt: '2026-12-07T10:00:15Z' })).toBe(false);
	});
});
