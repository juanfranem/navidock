import { describe, expect, it } from 'vitest';
import { translate } from '#lib/i18n/index.js';
import en from './i18n/en.json';
import es from './i18n/es.json';
import {
	cardSends,
	connectionSends,
	ERROR_CODES,
	pluginErrorMessage,
	pluginText,
	PROBLEM_CODES,
	problemMessage,
	secretMoved
} from './messages';

const api = (status: number, code: string, resetAt?: string) => ({
	kind: 'api' as const,
	status,
	code,
	problems: [],
	versions: [],
	...(resetAt ? { resetAt } : {})
});

describe('plugin messages', () => {
	it('es has exactly the keys of en', () => {
		expect(Object.keys(es).sort()).toEqual(Object.keys(en).sort());
	});

	it('are added to the dictionaries when this module loads', () => {
		expect(translate('es', 'plugins.title')).toBe(es['plugins.title']);
		expect(translate('en', 'plugins.error.busy')).toBe(en['plugins.error.busy']);
	});
});

describe('pluginErrorMessage', () => {
	it('has an en message for every code', () => {
		for (const code of ERROR_CODES) {
			const m = pluginErrorMessage(api(409, code), 'en');
			expect(Object.hasOwn(en, m.key), code).toBe(true);
			expect(m.key).toBe(`plugins.error.${code}`);
		}
	});

	it('falls back on the status', () => {
		expect(pluginErrorMessage({ kind: 'network' }, 'en')).toEqual({
			key: 'plugins.error.network'
		});
		expect(pluginErrorMessage(api(401, ''), 'en').key).toBe('plugins.error.unauthenticated');
		expect(pluginErrorMessage(api(403, 'csrf'), 'en').key).toBe('plugins.error.forbidden');
		expect(pluginErrorMessage(api(500, 'internal'), 'en')).toEqual({
			key: 'plugins.error.unknown',
			params: { status: 500 }
		});
	});

	it('says when GitHub lets us try again', () => {
		const m = pluginErrorMessage(api(429, 'github_rate_limited', '2026-12-07T18:30:00Z'), 'en');
		expect(m.key).toBe('plugins.error.github_rate_limited_until');
		expect(m.params?.time).toMatch(/\d{1,2}:30/);
		expect(pluginErrorMessage(api(429, 'github_rate_limited', 'soon'), 'en').key).toBe(
			'plugins.error.github_rate_limited'
		);
	});
});

describe('problemMessage', () => {
	it('has an en message for every code', () => {
		for (const code of PROBLEM_CODES) {
			expect(Object.hasOwn(en, problemMessage(code).key), code).toBe(true);
		}
	});

	it('shows unknown codes as they are', () => {
		expect(problemMessage('brand_new')).toEqual({
			key: 'plugins.problem.unknown',
			params: { code: 'brand_new' }
		});
	});
});

describe('pluginText', () => {
	const texts = { en: { name: 'Demo', only: 'English' }, es: { name: 'Demostración' } };
	it('uses the locale, then English, then the fallback', () => {
		expect(pluginText(texts, 'name', 'es', 'id')).toBe('Demostración');
		expect(pluginText(texts, 'only', 'es', 'id')).toBe('English');
		expect(pluginText(texts, 'none', 'es', 'id')).toBe('id');
		expect(pluginText(texts, 'toString', 'en', 'id')).toBe('id');
		expect(pluginText(undefined, 'name', 'en', 'id')).toBe('id');
	});
});

describe('cardSends', () => {
	const tr = (loc: 'en' | 'es') => (key: string, params?: Record<string, string | number>) =>
		translate(loc, key, params);
	const label = (key: string, fallback: string) =>
		({ 'f.url': 'Address', 'f.a': 'Token', 'f.b': 'City' })[key] ?? fallback;
	const fields = [
		{ key: 'a', labelKey: 'f.a' },
		{ key: 'b', labelKey: 'f.b' }
	];

	it('says where requests go and which fields travel, quoted per language', () => {
		const card = { type: 'x', labelKey: 'x', urlField: { key: 'url', labelKey: 'f.url' }, fields };
		expect(cardSends(card, tr('en'), label, 'en')).toBe(
			'Requests go to the address in “Address”. Fields sent: “Token” and “City”.'
		);
		expect(cardSends(card, tr('es'), label, 'es')).toBe(
			'Las peticiones van a la dirección de «Address». Campos enviados: «Token» y «City».'
		);
	});

	it('shows the scheme and warns about plain http', () => {
		const card = { type: 'x', labelKey: 'x', host: 'api.lan', scheme: 'http', fields };
		expect(cardSends(card, tr('en'), label, 'en')).toBe(
			'Requests go to http://api.lan. Fields sent: “Token” and “City”. They travel unencrypted, over plain http.'
		);
		expect(cardSends({ ...card, scheme: 'https', fields: [] }, tr('en'), label, 'en')).toBe(
			'Requests go to https://api.lan. No other fields are sent.'
		);
	});

	it('says when the destination is unknown', () => {
		expect(cardSends({ type: 'x', labelKey: 'x', fields: [] }, tr('en'), label, 'en')).toBe(
			'Where this card sends its fields is unknown.'
		);
		// A card sending to a connection the preview does not describe.
		expect(
			cardSends({ type: 'x', labelKey: 'x', connection: true, fields: [] }, tr('en'), label, 'en')
		).toBe('Where this card sends its fields is unknown.');
	});

	// M8f: requests that start at the connection's address.
	const conn = { labelKey: 'c', urlField: { key: 'url', labelKey: 'f.url' } };
	it('names the connection address and its fields with the card fields', () => {
		const card = {
			type: 'x',
			labelKey: 'x',
			connection: true,
			fields: [fields[0]],
			connectionFields: [fields[1]]
		};
		expect(cardSends(card, tr('en'), label, 'en', conn)).toBe(
			'Requests go to the address in “Address” of the connection. Fields sent: “Token” and “City”.'
		);
		expect(cardSends(card, tr('es'), label, 'es', conn)).toBe(
			'Las peticiones van a la dirección de «Address» de la conexión. Campos enviados: «Token» y «City».'
		);
	});
});

describe('connectionSends', () => {
	const tr = (loc: 'en' | 'es') => (key: string, params?: Record<string, string | number>) =>
		translate(loc, key, params);
	const label = (key: string, fallback: string) =>
		({ c: 'Homebox server', 'f.url': 'Address', 'c.key': 'API token' })[key] ?? fallback;
	const conn = { labelKey: 'c', urlField: { key: 'url', labelKey: 'f.url' } };

	it('says where the connection and its secret go', () => {
		expect(connectionSends(conn, tr('en'), label)).toBe(
			'“Homebox server”: requests go to the address you type in “Address”.'
		);
		const header = {
			...conn,
			secret: { labelKey: 'c.key', in: 'header' as const, name: 'X-Api-Key' }
		};
		expect(connectionSends(header, tr('en'), label)).toBe(
			'“Homebox server”: requests go to the address you type in “Address”. The secret “API token” is sent only to that address, in the X-Api-Key header; the plugin never sees it.'
		);
		const query = { ...conn, secret: { labelKey: 'c.key', in: 'query' as const, name: 'apikey' } };
		expect(connectionSends(query, tr('es'), label)).toBe(
			'«Homebox server»: las peticiones van a la dirección que escribas en «Address». El secreto «API token» se envía solo a esa dirección, como parámetro apikey de la consulta; el plugin nunca lo ve.'
		);
	});
});

// #75 (D's warning): an update that moves the saved secret says so.
describe('secretMoved', () => {
	const tr = (loc: 'en' | 'es') => (key: string, params?: Record<string, string | number>) =>
		translate(loc, key, params);
	const header = { in: 'header' as const, name: 'X-Api-Key' };
	const query = { in: 'query' as const, name: 'apikey' };

	it('says nothing when the secret stays where it was', () => {
		expect(secretMoved(header, header, tr('en'))).toBeNull();
		// Header names are case-insensitive.
		expect(secretMoved(header, { in: 'header', name: 'x-api-key' }, tr('en'))).toBeNull();
		// No secret before or after: nothing saved is moved.
		expect(secretMoved(undefined, header, tr('en'))).toBeNull();
		expect(secretMoved(header, undefined, tr('en'))).toBeNull();
	});

	it('warns when the secret moves to the query or another name', () => {
		expect(secretMoved(header, query, tr('en'))).toBe(
			'This version changes how your saved secret is sent: before in the X-Api-Key header, now as the apikey query parameter. Update only if you trust this change.'
		);
		expect(secretMoved(header, query, tr('es'))).toBe(
			'Esta versión cambia cómo se envía tu secreto guardado: antes en la cabecera X-Api-Key, ahora como parámetro apikey de la consulta. Actualiza solo si confías en este cambio.'
		);
		expect(secretMoved(header, { in: 'header', name: 'Authorization' }, tr('en'))).toContain(
			'now in the Authorization header'
		);
		// Query parameter names are case-sensitive.
		expect(secretMoved(query, { in: 'query', name: 'ApiKey' }, tr('en'))).not.toBeNull();
	});
});
