import { describe, expect, it } from 'vitest';
import en from '#lib/i18n/en.json';
import {
	CONDITIONS,
	ERROR_CODES,
	condition,
	conditionKey,
	errorKey,
	errorParams,
	pluginId,
	readForecast,
	readList,
	relativeTime,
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

	it('translates the states of plugin cards', () => {
		expect(errorKey('not_installed')).toBe('integration.error.not_installed');
		expect(errorKey('plugin_error')).toBe('integration.error.plugin_error');
		expect(errorKey('invalid_options')).toBe('integration.error.invalid_options');
		expect(en['integration.error.not_installed']).toContain('{id}');
		expect(en['integration.error.invalid_options']).toContain('Edit this card');
		expect(errorParams({ code: 'not_installed', at: '' }, 'news.feed')).toEqual({
			status: '',
			id: 'news'
		});
		expect(errorParams({ code: 'upstream_status', status: 502, at: '' }, 'x')).toEqual({
			status: 502,
			id: 'x'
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

describe('weekday', () => {
	it('names the calendar day in any time zone', () => {
		expect(weekday('2026-01-01', 'en')).toBe('Thu');
		expect(weekday('bad', 'en')).toBe('bad');
	});
});
