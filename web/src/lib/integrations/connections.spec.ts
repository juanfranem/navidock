import { describe, expect, it } from 'vitest';
import type { CardSpec, ConnectionSpec } from '#lib/api/integrations.js';
import type { ConfigDocument, Connection } from '#lib/config/types.js';
import {
	connectionOrigin,
	keyState,
	keyWarning,
	plainHttp,
	sameBinding,
	usedBy,
	validateConnection
} from './connections.js';

const spec: ConnectionSpec = {
	labelKey: 'conn',
	fields: [{ key: 'url', type: 'url', labelKey: 'u', required: true }],
	urlField: 'url',
	insecureTls: true,
	testable: true
};

describe('keyWarning', () => {
	const secret = { labelKey: 'k', in: 'header' as const, name: 'Authorization' };
	it('warns about a key for another address, and a missing key unless it is optional', () => {
		expect(keyWarning({ ...spec, secret }, 'other')).toBe(true);
		expect(keyWarning({ ...spec, secret }, 'none')).toBe(true);
		expect(keyWarning({ ...spec, secret: { ...secret, optional: true } }, 'other')).toBe(true);
		expect(keyWarning({ ...spec, secret: { ...secret, optional: true } }, 'none')).toBe(false);
		expect(keyWarning({ ...spec, secret }, 'saved')).toBe(false);
	});
});

describe('connection address', () => {
	it('is the origin of the url field, or the fixed origin', () => {
		expect(connectionOrigin(spec, { url: ' https://jf.lan:8096/web ' })).toBe(
			'https://jf.lan:8096'
		);
		expect(connectionOrigin(spec, { url: 'nope' })).toBe('');
		expect(connectionOrigin(spec, { url: 'ftp://x' })).toBe('');
		expect(connectionOrigin(spec, {})).toBe('');
		const fixed = { ...spec, urlField: undefined, origin: 'https://api.example' };
		expect(connectionOrigin(fixed, {})).toBe('https://api.example');
	});

	it('flags plain http', () => {
		expect(plainHttp(spec, { url: 'http://jf.lan' })).toBe(true);
		expect(plainHttp(spec, { url: 'https://jf.lan' })).toBe(false);
	});

	it('keeps a saved key only for the same integration, address and TLS checks', () => {
		const saved = { id: 'k', integration: 'jf', name: 'A', options: { url: 'https://a.lan/x' } };
		expect(sameBinding(spec, { ...saved, options: { url: 'https://a.lan/y' } }, saved)).toBe(true);
		expect(sameBinding(spec, { ...saved, options: { url: 'https://b.lan' } }, saved)).toBe(false);
		expect(sameBinding(spec, { ...saved, integration: 'other' }, saved)).toBe(false);
		expect(sameBinding(spec, { ...saved, insecureTls: true }, saved)).toBe(false);
		expect(sameBinding(spec, saved, { ...saved, insecureTls: true })).toBe(true);
	});
});

describe('keyState', () => {
	const saved = { id: 'k', integration: 'jf', name: 'A', options: { url: 'https://a.lan' } };
	const on = { set: true as const, matches: true, updatedAt: '' };
	type Pending = Parameters<typeof keyState>[3];
	type Status = Parameters<typeof keyState>[4];
	const ks = (draft: Connection, pending: Pending, status: Status) =>
		keyState(spec, draft, saved, pending, status);

	it('puts pending changes first, then the server state for the draft', () => {
		expect(
			ks(
				saved,
				{
					kind: 'set',
					value: 'x',
					bound: { integration: 'jf', origin: 'https://a.lan', insecureTls: false }
				},
				on
			)
		).toBe('pending');
		expect(ks(saved, { kind: 'remove' }, on)).toBe('removing');
		expect(ks(saved, undefined, undefined)).toBe('loading');
		expect(ks(saved, undefined, null)).toBe('unknown');
		expect(ks(saved, undefined, { set: false })).toBe('none');
		expect(ks(saved, undefined, on)).toBe('saved');
		expect(ks(saved, undefined, { ...on, matches: false })).toBe('other');
		expect(ks({ ...saved, options: { url: 'https://b.lan' } }, undefined, on)).toBe('other');
		expect(keyState(spec, saved, undefined, undefined, on)).toBe('other');
	});

	it('binds a key waiting for Save to what it was typed for', () => {
		const bound = { integration: 'jf', origin: 'https://a.lan', insecureTls: false };
		const set = { kind: 'set' as const, value: 'x', bound };
		expect(ks(saved, set, undefined)).toBe('pending');
		expect(ks({ ...saved, options: { url: 'https://a.lan/p' } }, set, undefined)).toBe('pending');
		expect(ks({ ...saved, options: { url: 'https://b.lan' } }, set, undefined)).toBe('other');
		expect(ks({ ...saved, insecureTls: true }, set, undefined)).toBe('other');
		expect(ks({ ...saved, integration: 'x' }, set, undefined)).toBe('other');
	});
});

describe('validateConnection', () => {
	it('checks the name and the options', () => {
		expect(validateConnection(spec, ' ', {})).toEqual([
			{ path: 'name', code: 'required' },
			{ path: 'options.url', code: 'required' }
		]);
		expect(validateConnection(spec, 'x'.repeat(101), { url: 'https://a.lan' })).toEqual([
			{ path: 'name', code: 'too_long' }
		]);
		expect(validateConnection(spec, 'Media', { url: 'https://a.lan' })).toEqual([]);
	});
});

describe('usedBy', () => {
	const card: CardSpec = {
		type: 'jf.latest',
		labelKey: 'l',
		fields: [{ key: 'server', type: 'connection', labelKey: 's', required: true }],
		view: 'list',
		stat: false,
		ttlSec: 60,
		w: 1,
		h: 1
	};
	const lookup = (type: string) => (type === card.type ? { spec: card } : undefined);
	const doc: ConfigDocument = {
		version: 9,
		boards: [
			{
				id: 'b',
				slug: 'b',
				title: 'B',
				sections: [
					{
						id: 's',
						title: '',
						span: 1,
						cards: [
							{ id: 'c1', type: 'jf.latest', w: 1, h: 1, options: { server: 'k1' } },
							{ id: 'c2', type: 'jf.latest', w: 1, h: 1, options: { server: 'k2' } },
							{ id: 'c3', type: 'link', w: 1, h: 1, options: { server: 'k1' } },
							{ id: 'c4', type: 'jf.latest', w: 1, h: 1, options: null }
						]
					}
				]
			}
		]
	};

	it('counts the cards naming the connection in a connection field', () => {
		expect(usedBy(doc, 'k1', lookup)).toBe(1);
		expect(usedBy(doc, 'k3', lookup)).toBe(0);
	});
});
