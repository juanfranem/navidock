import { describe, expect, it } from 'vitest';
import { get } from 'svelte/store';
import en from './en.json';
import { detectLocale, dictionaries, locale, t, translate } from './index';

describe('dictionaries', () => {
	it.each(Object.entries(dictionaries))('%s has exactly the keys of en', (_, dict) => {
		expect(Object.keys(dict).sort()).toEqual(Object.keys(en).sort());
	});
});

describe('detectLocale', () => {
	it.each([
		[['es-ES', 'en'], 'es'],
		[['es'], 'es'],
		[['fr-FR', 'es-MX'], 'es'],
		[['en-GB'], 'en'],
		[['fr', 'de'], 'en'],
		[[], 'en']
	])('%j -> %s', (languages, want) => {
		expect(detectLocale(languages)).toBe(want);
	});
});

describe('translate', () => {
	it('translates and interpolates params', () => {
		expect(translate('es', 'health.ok', { version: '1.0' })).toBe(
			'Servidor en línea · versión 1.0'
		);
	});

	it('leaves unknown params untouched', () => {
		expect(translate('en', 'health.ok')).toBe('Server online · version {version}');
	});

	it('falls back to en, then to the key', () => {
		const dicts = { en: { a: 'A' }, es: {} };
		expect(translate('es', 'a', undefined, dicts)).toBe('A');
		expect(translate('es', 'missing', undefined, dicts)).toBe('missing');
	});
});

describe('t store', () => {
	it('follows the current locale', () => {
		locale.set('en');
		expect(get(t)('health.error')).toBe('Server unreachable');
		locale.set('es');
		expect(get(t)('health.error')).toBe('Servidor no disponible');
	});
});
