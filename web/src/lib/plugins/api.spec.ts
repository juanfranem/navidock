import { describe, expect, it, vi } from 'vitest';
import {
	checkUpdates,
	installPlugin,
	listPlugins,
	previewPlugin,
	removePlugin,
	rollbackPlugin,
	updatePlugin
} from './api';

function reply(status: number, body: unknown, headers: Record<string, string> = {}) {
	return vi.fn<typeof fetch>(() =>
		Promise.resolve(
			new Response(status === 204 ? null : typeof body === 'string' ? body : JSON.stringify(body), {
				status,
				headers
			})
		)
	);
}

const listBody = {
	plugins: [
		{
			id: 'demo',
			source: 'github.com/acme/demo',
			version: '1.1.0',
			previousVersion: '1.0.0',
			installedAt: '2026-12-01T00:00:00Z',
			nameKey: 'plugin.name',
			hosts: ['api.example.org']
		},
		{
			id: 'bad',
			source: 'github.com/acme/bad',
			version: '1.0.0',
			installedAt: 'x',
			error: 'checksum_mismatch'
		},
		{ id: 42 }
	],
	i18n: { demo: { en: { 'plugin.name': 'Demo' } } }
};

const previewBody = {
	source: 'github.com/acme/demo',
	versions: [
		{ version: '1.2.0', error: 'host_too_old' },
		{ version: '1.1.0', publishedAt: '2026-12-01T00:00:00Z' }
	],
	plugin: {
		id: 'demo',
		version: '1.1.0',
		publishedAt: '2026-12-01T00:00:00Z',
		sha256: 'ab'.repeat(32),
		nameKey: 'plugin.name',
		descriptionKey: 'plugin.description',
		hosts: ['api.example.org', '*.lan'],
		hostRisks: { '*.lan': 'wide_wildcard' },
		cards: [
			{
				type: 'demo.card',
				labelKey: 'card',
				urlField: { key: 'server', labelKey: 'f.server' },
				fields: [{ key: 'limit', labelKey: 'f.limit' }]
			},
			{
				type: 'demo.fixed',
				labelKey: 'card2',
				host: 'api.example.org',
				scheme: 'https',
				fields: []
			}
		],
		savedSecrets: [] as unknown[],
		i18n: { en: { 'plugin.name': 'Demo' } }
	}
};

const body = (f: ReturnType<typeof reply>): unknown =>
	JSON.parse(f.mock.calls[0][1]!.body as string);

describe('listPlugins', () => {
	it('parses the list and drops odd entries', async () => {
		const f = reply(200, listBody);
		const res = await listPlugins(f);
		expect(f).toHaveBeenCalledWith(
			'/api/plugins',
			expect.objectContaining({ method: 'GET', cache: 'no-store' })
		);
		expect(res).toEqual({
			ok: true,
			value: {
				plugins: [{ ...listBody.plugins[0] }, { ...listBody.plugins[1], hosts: [] }],
				i18n: listBody.i18n
			}
		});
	});

	it('reports login_required', async () => {
		expect(await listPlugins(reply(403, { error: 'login_required' }))).toEqual({
			ok: false,
			error: { kind: 'api', status: 403, code: 'login_required', problems: [], versions: [] }
		});
	});

	it('reports network failures and non-JSON errors', async () => {
		expect(await listPlugins(vi.fn(() => Promise.reject(new Error('x'))))).toEqual({
			ok: false,
			error: { kind: 'network' }
		});
		expect(await listPlugins(reply(502, 'Bad gateway'))).toEqual({
			ok: false,
			error: { kind: 'api', status: 502, code: '', problems: [], versions: [] }
		});
		expect(await listPlugins(reply(200, 'not json'))).toEqual({
			ok: false,
			error: { kind: 'api', status: 200, code: '', problems: [], versions: [] }
		});
	});
});

describe('previewPlugin', () => {
	it('sends the source (and version) and parses the preview', async () => {
		const f = reply(200, previewBody);
		const res = await previewPlugin('acme/demo', undefined, f);
		expect(f.mock.calls[0][0]).toBe('/api/plugins/preview');
		expect(body(f)).toEqual({ source: 'acme/demo' });
		expect(res).toEqual({ ok: true, value: previewBody });

		const g = reply(200, previewBody);
		await previewPlugin('acme/demo', '1.1.0', g);
		expect(body(g)).toEqual({ source: 'acme/demo', version: '1.1.0' });
	});

	it('parses the connection and drops an odd secret (M8f)', async () => {
		const plugin = {
			...previewBody.plugin,
			cards: [
				{
					type: 'demo.card',
					labelKey: 'card',
					connection: true,
					fields: [],
					connectionFields: [{ key: 'site', labelKey: 'c.site' }, { key: 1 }]
				}
			],
			connection: {
				labelKey: 'conn',
				urlField: { key: 'url', labelKey: 'c.url' },
				secret: { labelKey: 'c.key', in: 'header', name: 'X-Api-Key' }
			}
		};
		const res = await previewPlugin('acme/demo', undefined, reply(200, { ...previewBody, plugin }));
		expect(res.ok && res.value.plugin.connection).toEqual(plugin.connection);
		expect(res.ok && res.value.plugin.cards[0]).toEqual({
			type: 'demo.card',
			labelKey: 'card',
			connection: true,
			fields: [],
			connectionFields: [{ key: 'site', labelKey: 'c.site' }]
		});
		const odd = { ...plugin, connection: { ...plugin.connection, secret: { in: 'cookie' } } };
		const res2 = await previewPlugin(
			'acme/demo',
			undefined,
			reply(200, { ...previewBody, plugin: odd })
		);
		expect(res2.ok && res2.value.plugin.connection).toEqual({
			labelKey: 'conn',
			urlField: { key: 'url', labelKey: 'c.url' }
		});
	});

	// #75: where saved secrets were sent; anything odd counts as unknown.
	it('parses the saved secrets, odd ones as unknown', async () => {
		const plugin = {
			...previewBody.plugin,
			savedSecrets: [{ in: 'header', name: 'x-api-key' }, {}, { in: 'cookie', name: 'k' }, 3]
		};
		const res = await previewPlugin('acme/demo', undefined, reply(200, { ...previewBody, plugin }));
		expect(res.ok && res.value.plugin.savedSecrets).toEqual([
			{ in: 'header', name: 'x-api-key' },
			{},
			{},
			{}
		]);
		const without = { ...previewBody.plugin, savedSecrets: undefined };
		const res2 = await previewPlugin(
			'acme/demo',
			undefined,
			reply(200, { ...previewBody, plugin: without })
		);
		expect(res2.ok && res2.value.plugin.savedSecrets).toEqual([]);
	});

	it('returns package problems, refused versions and the rate-limit reset', async () => {
		const problems = [{ path: 'manifest.cards[0].view', code: 'unsupported_view' }];
		expect(
			await previewPlugin('a/b', '1.0.0', reply(422, { error: 'invalid_plugin', problems }))
		).toEqual({
			ok: false,
			error: { kind: 'api', status: 422, code: 'invalid_plugin', problems, versions: [] }
		});
		const versions = [{ version: '2.0.0', error: 'host_too_old' }];
		expect(
			await previewPlugin(
				'a/b',
				undefined,
				reply(422, { error: 'no_compatible_version', versions })
			)
		).toEqual({
			ok: false,
			error: { kind: 'api', status: 422, code: 'no_compatible_version', problems: [], versions }
		});
		expect(
			await previewPlugin(
				'a/b',
				undefined,
				reply(429, { error: 'github_rate_limited', resetAt: '2026-12-07T18:00:00Z' })
			)
		).toEqual({
			ok: false,
			error: {
				kind: 'api',
				status: 429,
				code: 'github_rate_limited',
				problems: [],
				versions: [],
				resetAt: '2026-12-07T18:00:00Z'
			}
		});
	});
});

describe('changes', () => {
	it('install sends exactly the previewed digest', async () => {
		const f = reply(201, listBody);
		const res = await installPlugin('github.com/acme/demo', '1.1.0', 'ab'.repeat(32), f);
		expect(f.mock.calls[0][0]).toBe('/api/plugins');
		expect(f.mock.calls[0][1]!.method).toBe('POST');
		expect(body(f)).toEqual({
			source: 'github.com/acme/demo',
			version: '1.1.0',
			sha256: 'ab'.repeat(32)
		});
		expect(res.ok && res.value.plugins.length).toBe(2);
	});

	it('check, update, rollback and remove call their routes', async () => {
		const c = reply(200, { id: 'a b', version: '1.0.0', versions: [{ version: '1.1.0' }] });
		expect(await checkUpdates('a b', c)).toEqual({
			ok: true,
			value: { id: 'a b', version: '1.0.0', versions: [{ version: '1.1.0' }] }
		});
		expect(c.mock.calls[0][0]).toBe('/api/plugins/a%20b/check');

		const u = reply(200, listBody);
		await updatePlugin('demo', '1.1.0', 'cd', u);
		expect(u.mock.calls[0][0]).toBe('/api/plugins/demo/update');
		expect(body(u)).toEqual({ version: '1.1.0', sha256: 'cd' });

		const r = reply(200, listBody);
		expect((await rollbackPlugin('demo', r)).ok).toBe(true);
		expect(r.mock.calls[0][0]).toBe('/api/plugins/demo/rollback');

		const d = reply(204, '');
		expect(await removePlugin('demo', d)).toEqual({ ok: true, value: undefined });
		expect(d.mock.calls[0]).toEqual([
			'/api/plugins/demo',
			expect.objectContaining({ method: 'DELETE' })
		]);

		expect(
			await updatePlugin('demo', '1.1.0', 'cd', reply(409, { error: 'digest_changed' }))
		).toEqual({
			ok: false,
			error: { kind: 'api', status: 409, code: 'digest_changed', problems: [], versions: [] }
		});
	});
});
