import { describe, expect, it } from 'vitest';
import { get } from 'svelte/store';
import en from './en.json';
import { STYLE_KEYS, STYLE_OPTIONS } from '../theme/tokens.js';
import { GLYPH_IDS, glyphLabelKey } from '../icons/glyphs.js';
import { detectLocale, dictionaries, locale, t, translate } from './index';

describe('dictionaries', () => {
	it.each(Object.entries(dictionaries))('%s has exactly the keys of en', (_, dict) => {
		expect(Object.keys(dict).sort()).toEqual(Object.keys(en).sort());
	});
});

describe('lazy dictionaries', () => {
	// addMessages merges them into the main ones, so a shared key would
	// overwrite a main message for the rest of the page's life.
	const lazy = import.meta.glob<Record<string, string>>('../*/i18n/*.json', {
		eager: true,
		import: 'default'
	});
	it.each(Object.entries(lazy))('%s shares no key with the main dictionary', (_, dict) => {
		expect(Object.keys(dict).filter((k) => Object.hasOwn(en, k))).toEqual([]);
	});
});

describe('theme style words', () => {
	const words = STYLE_KEYS.flatMap((o) => STYLE_OPTIONS[o].map((w) => `theme.style.${o}.${w}`));
	it.each(Object.entries(dictionaries))('%s names every word of the theme editor', (_, dict) => {
		const d = dict as Record<string, string>;
		for (const key of words) expect(d[key], key).toBeTruthy();
	});
});

describe('glyph names', () => {
	it.each(Object.entries(dictionaries))('%s names every glyph and the picker', (_, dict) => {
		const d = dict as Record<string, string>;
		for (const id of GLYPH_IDS) expect(d[glyphLabelKey(id)], id).toBeTruthy();
		expect(d['form.sectionIcon']).toBeTruthy();
		expect(d['form.sectionIcon.none']).toBeTruthy();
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
