import { readFileSync } from 'node:fs';
import { describe, expect, it, vi } from 'vitest';
import { getCatalog, getValues, parseResult } from './integrations.js';

const json = (body: unknown, status = 200) =>
	vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status }));

const card = {
	type: 'demo.news',
	labelKey: 'news',
	fields: [
		{ key: 'url', type: 'url', labelKey: 'u', required: true },
		{ key: 'mode', type: 'select', labelKey: 'm', choices: [{ value: 'a', labelKey: 'a' }] },
		{ key: 'tags', type: 'list', labelKey: 't', items: 'text', maxItems: 3 }
	],
	view: 'list',
	stat: true,
	ttlSec: 600,
	w: 2,
	h: 2
};

describe('getCatalog', () => {
	it('parses the manifests', async () => {
		const fetcher = json({
			contract: 1,
			integrations: [
				{ id: 'demo', version: '1', contract: 1, cards: [card], i18n: { en: { news: 'News' } } }
			]
		});
		const got = await getCatalog(fetcher);
		expect(fetcher.mock.calls[0][0]).toBe('/api/integrations');
		expect(got).toEqual([
			{ id: 'demo', version: '1', contract: 1, cards: [card], i18n: { en: { news: 'News' } } }
		]);
	});

	it('keeps the category of a manifest and drops a non-string one (M16c)', async () => {
		const m = { version: '1', contract: 1, cards: [card], i18n: {} };
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{ id: 'a', category: 'media', ...m },
					{ id: 'b', category: 7, ...m },
					{ id: 'c', ...m }
				]
			})
		);
		expect(got?.map((x) => x.category)).toEqual(['media', undefined, undefined]);
	});

	it('keeps the remoteImages flag of a card type only when it is true (ADR 0067)', async () => {
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{
						id: 'demo',
						version: '1',
						contract: 1,
						cards: [
							{ ...card, type: 'demo.a', remoteImages: true },
							{ ...card, type: 'demo.b', remoteImages: 'yes' },
							{ ...card, type: 'demo.c' }
						],
						i18n: { en: { news: 'News' } }
					}
				]
			})
		);
		expect(got![0].cards.map((c) => c.remoteImages)).toEqual([true, undefined, undefined]);
	});

	it('keeps the private flag of a card type, and only when it is true', async () => {
		const fetcher = json({
			contract: 1,
			integrations: [
				{
					id: 'demo',
					version: '1',
					contract: 1,
					cards: [
						{ ...card, type: 'demo.cam', private: true },
						{ ...card, type: 'demo.open', private: 'yes' }
					],
					i18n: { en: {} }
				}
			]
		});
		const got = await getCatalog(fetcher);
		expect(got![0].cards[0].private).toBe(true);
		expect(got![0].cards[1].private).toBeUndefined();
	});

	it('drops bad manifests and cards', async () => {
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{ id: 'old', version: '1', contract: 2, cards: [card], i18n: {} },
					'nope',
					{
						id: 'demo',
						version: '1',
						contract: 1,
						cards: [
							card,
							{ ...card, type: 'demo.live', view: 'progress', ttlSec: 30 },
							{ ...card, type: 'demo.bad', view: 'calendar' },
							{ ...card, type: 'demo.bad2', fields: [{ key: 'x', type: 'color', labelKey: 'x' }] },
							{ ...card, type: 'demo.bad3', fields: [{ key: 'x', type: 'select', labelKey: 'x' }] },
							{ ...card, type: 'demo.bad4', fields: [{ key: 'x', type: 'list', labelKey: 'x' }] }
						],
						i18n: { en: { news: 'News', n: 5 }, es: 'x' }
					}
				]
			})
		);
		expect(got).toHaveLength(1);
		expect(got![0].cards.map((c) => c.type)).toEqual(['demo.news', 'demo.live']);
		expect(got![0].cards[1]).toMatchObject({ view: 'progress', ttlSec: 30 });
		expect(got![0].i18n).toEqual({ en: { news: 'News' } });
	});

	it('keeps cards of every host view', async () => {
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{
						id: 'demo',
						version: '1',
						contract: 1,
						cards: ['list', 'forecast', 'status', 'counts', 'gauge', 'chart', 'posters'].map(
							(view) => ({
								...card,
								type: `demo.${view}`,
								view
							})
						),
						i18n: {}
					}
				]
			})
		);
		expect(got![0].cards.map((c) => c.view)).toEqual([
			'list',
			'forecast',
			'status',
			'counts',
			'gauge',
			'chart',
			'posters'
		]);
	});

	it('keeps the integration a connection field names, and such a card needs no connection of its own', async () => {
		const upcoming = {
			...card,
			type: 'arr.upcoming',
			fields: [
				{ key: 'sonarr', type: 'connection', labelKey: 's', integration: 'sonarr' },
				{ key: 'radarr', type: 'connection', labelKey: 'r', integration: 'radarr' }
			]
		};
		const classic = {
			...card,
			type: 'arr.classic',
			fields: [{ key: 'connection', type: 'connection', labelKey: 'c', required: true }]
		};
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{ id: 'arr', version: '1', contract: 1, cards: [upcoming, classic], i18n: {} }
				]
			})
		);
		expect(got![0].connection).toBeUndefined();
		expect(got![0].cards.map((c) => c.type)).toEqual(['arr.upcoming']);
		expect(got![0].cards[0].fields[0].integration).toBe('sonarr');
		expect(got![0].cards[0].fields[0].required).toBeUndefined();
	});

	it('parses the connection spec and keeps connection fields only with one', async () => {
		const connection = {
			labelKey: 'conn',
			fields: [{ key: 'url', type: 'url', labelKey: 'u', required: true }],
			urlField: 'url',
			insecureTls: true,
			secret: { labelKey: 'key', helpKey: 'keyHelp', in: 'header', name: 'X-Key' },
			testable: true
		};
		const linked = {
			...card,
			type: 'demo.linked',
			fields: [{ key: 'connection', type: 'connection', labelKey: 'c', required: true }]
		};
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{ id: 'demo', version: '1', contract: 1, cards: [linked], i18n: {}, connection },
					{ id: 'bare', version: '1', contract: 1, cards: [card, linked], i18n: {} },
					{
						id: 'odd',
						version: '1',
						contract: 1,
						cards: [linked],
						i18n: {},
						connection: { ...connection, secret: { labelKey: 'k', in: 'cookie', name: 'x' } }
					}
				]
			})
		);
		expect(got![0].connection).toEqual({ ...connection, actionSwitch: false });
		expect(got![0].cards.map((c) => c.type)).toEqual(['demo.linked']);
		expect(got![1].connection).toBeUndefined();
		expect(got![1].cards.map((c) => c.type)).toEqual(['demo.news']);
		expect(got![2].connection).toBeUndefined();
		expect(got![2].cards).toEqual([]);
	});

	it('reads the secret prefix, suffix and optional', async () => {
		const secret = {
			labelKey: 'key',
			in: 'header',
			name: 'Authorization',
			prefix: 'MediaBrowser Token="',
			suffix: '"',
			optional: true
		};
		const got = await getCatalog(
			json({
				contract: 1,
				integrations: [
					{
						id: 'demo',
						version: '1',
						contract: 1,
						cards: [],
						i18n: {},
						connection: {
							labelKey: 'conn',
							fields: [{ key: 'url', type: 'url', labelKey: 'u', required: true }],
							urlField: 'url',
							insecureTls: false,
							secret: { ...secret, extra: 1 },
							testable: false
						}
					}
				]
			})
		);
		expect(got![0].connection!.secret).toEqual(secret);
	});

	it('returns null on errors', async () => {
		expect(await getCatalog(json({}, 500))).toBeNull();
		expect(await getCatalog(json({ contract: 1 }))).toBeNull();
		expect(await getCatalog(vi.fn().mockRejectedValue(new Error('offline')))).toBeNull();
	});
});

describe('getValues', () => {
	it('asks for the ids only and parses the results', async () => {
		const ok = {
			value: { stat: { value: '3', unit: 'new', extra: 1 }, data: { items: [] } },
			fetchedAt: '2026-01-01T00:00:00Z',
			stale: false,
			error: null
		};
		const failed = {
			value: null,
			fetchedAt: null,
			stale: false,
			error: { code: 'upstream_status', status: 503, at: '2026-01-01T00:00:00Z' }
		};
		const fetcher = json({ a: ok, 'b c': failed, d: 'junk', e: { value: null, error: null } });
		const got = await getValues(['a', 'b c'], fetcher);
		expect(fetcher.mock.calls[0][0]).toBe('/api/values?cards=a,b%20c');
		expect(got).toEqual({
			a: { ...ok, value: { stat: { value: '3', unit: 'new' }, data: { items: [] } } },
			'b c': failed
		});
	});

	it('keeps the permission name of a missing_permission error', async () => {
		const err = (permission: unknown) => ({
			value: null,
			fetchedAt: null,
			stale: false,
			error: { code: 'missing_permission', permission, at: 'x' }
		});
		const got = await getValues(['a', 'b'], json({ a: err('SHARE:READ_ANY'), b: err(5) }));
		expect(got!.a.error).toEqual({
			code: 'missing_permission',
			permission: 'SHARE:READ_ANY',
			at: 'x'
		});
		expect(got!.b.error).toEqual({ code: 'missing_permission', at: 'x' });
	});

	it('sends nothing for no ids', async () => {
		const fetcher = vi.fn();
		expect(await getValues([], fetcher)).toEqual({});
		expect(fetcher).not.toHaveBeenCalled();
	});

	it('returns null on errors', async () => {
		expect(await getValues(['a'], json({}, 400))).toBeNull();
		expect(await getValues(['a'], json([1]))).toBeNull();
		expect(await getValues(['a'], vi.fn().mockRejectedValue(new Error('offline')))).toBeNull();
	});
});

describe('getValues with reserved ids', () => {
	it('keeps ids such as __proto__ and constructor as own entries', async () => {
		const r = { value: null, fetchedAt: null, stale: false, error: { code: 'x', at: 'a' } };
		const got = await getValues(
			['__proto__', 'constructor'],
			vi
				.fn()
				.mockResolvedValue(
					new Response(
						'{"__proto__":' + JSON.stringify(r) + ',"constructor":' + JSON.stringify(r) + '}'
					)
				)
		);
		expect(Object.hasOwn(got!, '__proto__')).toBe(true);
		expect(Object.getPrototypeOf(got)).toBe(Object.prototype);
		expect(got!.constructor).toEqual(r);
	});
});

describe('connection secrets (shared with Go: testdata/secret-cases.json)', () => {
	const cases = JSON.parse(
		readFileSync(
			new URL('../../../../internal/integration/testdata/secret-cases.json', import.meta.url),
			'utf8'
		)
	) as { name: string; secret: Record<string, unknown>; valid: boolean }[];
	const conn = (secret: unknown) => ({
		id: 'demo',
		version: '1',
		contract: 1,
		cards: [card],
		i18n: {},
		connection: {
			labelKey: 'c',
			fields: [{ key: 'url', type: 'url', labelKey: 'u', required: true }],
			urlField: 'url',
			insecureTls: true,
			testable: true,
			secret
		}
	});

	it('keeps a connection for every secret the host accepts', async () => {
		for (const c of cases.filter((c) => c.valid)) {
			const got = await getCatalog(json({ contract: 1, integrations: [conn(c.secret)] }));
			expect(got?.[0].connection?.secret?.in, c.name).toBe(c.secret.in);
			expect(got?.[0].connection?.secret?.name, c.name).toBe(c.secret.name ?? '');
		}
	});

	it('reads the user field of a password and drops a secret of an unknown kind', async () => {
		const pw = cases.find((c) => c.secret.in === 'session' && c.secret.userField)!;
		const got = await getCatalog(json({ contract: 1, integrations: [conn(pw.secret)] }));
		expect(got?.[0].connection?.secret?.userField).toBe('user');
		const basic = cases.find((c) => c.secret.in === 'basic' && c.secret.userField)!;
		const gotBasic = await getCatalog(json({ contract: 1, integrations: [conn(basic.secret)] }));
		expect(gotBasic?.[0].connection?.secret?.userField).toBe('user');
		const sub = cases.find((c) => c.secret.in === 'subsonic' && c.secret.userField)!;
		const gotSub = await getCatalog(json({ contract: 1, integrations: [conn(sub.secret)] }));
		expect(gotSub?.[0].connection?.secret?.userField).toBe('user');
		const bad = await getCatalog(
			json({ contract: 1, integrations: [conn({ labelKey: 'k', in: 'cookie', name: 'x' })] })
		);
		expect(bad?.[0].connection).toBeUndefined();
	});

	it('keeps an address secret, which has neither a name nor a url field (ADR 0063)', async () => {
		const m = {
			...conn({ labelKey: 'k', helpKey: 'h', in: 'address', name: '' }),
			connection: {
				labelKey: 'c',
				fields: [],
				insecureTls: false,
				testable: true,
				secret: { labelKey: 'k', helpKey: 'h', in: 'address', name: '' }
			}
		};
		const got = await getCatalog(json({ contract: 1, integrations: [m] }));
		expect(got?.[0].connection?.secret).toEqual({
			labelKey: 'k',
			helpKey: 'h',
			in: 'address',
			name: ''
		});
		expect(got?.[0].connection?.urlField).toBeUndefined();
	});
});

describe('connection actionSwitch (ADR 0073)', () => {
	const m = (actionSwitch: unknown) => ({
		id: 'demo',
		version: '1',
		contract: 1,
		cards: [card],
		i18n: {},
		connection: {
			labelKey: 'c',
			fields: [],
			origin: 'https://a.example',
			insecureTls: false,
			testable: false,
			actionSwitch
		}
	});

	it('is true only for the literal true', async () => {
		for (const [v, want] of [
			[true, true],
			[false, false],
			['true', false],
			[1, false],
			[undefined, false]
		] as const) {
			const got = await getCatalog(json({ contract: 1, integrations: [m(v)] }));
			expect(got?.[0].connection?.actionSwitch, String(v)).toBe(want);
		}
	});
});

describe('parseResult stat', () => {
	it('keeps the label keys of a stat', () => {
		const r = parseResult({
			value: { data: {}, stat: { value: '30', unit: 'min', labelKeys: 'statusOL statusCHRG' } }
		});
		expect(r?.value?.stat).toEqual({ value: '30', unit: 'min', labelKeys: 'statusOL statusCHRG' });
	});

	it('ignores label keys that are not a string', () => {
		const r = parseResult({ value: { data: {}, stat: { value: '1', labelKeys: ['a'] } } });
		expect(r?.value?.stat).toEqual({ value: '1' });
	});
});
