import { describe, expect, it } from 'vitest';
import hostCases from '#lib/config/testdata/host-cases.json';
import { SEARCH_ENGINES, buildSearchUrl, engineTemplate } from './search.js';

const TEXTS = [
	'plain',
	'two words',
	'a&b=c',
	'what#is',
	'100% sure',
	`it's "quoted"`,
	'ñandú 日本語 😀',
	'a/b?c',
	'../../etc',
	'%s',
	'http://evil.example/'
];

describe('SEARCH_ENGINES', () => {
	it('has https templates with the slot exactly once, in the path or the query', () => {
		for (const [id, template] of Object.entries(SEARCH_ENGINES)) {
			const u = new URL(template.replace('%s', 'x'));
			expect(template.startsWith('https://'), id).toBe(true);
			expect(template.split('%s').length - 1, id).toBe(1);
			expect(u.host, id).not.toContain('x');
			expect(u.hash, id).toBe('');
		}
	});

	it('is the list the server knows (one valid shared case per engine)', () => {
		const shared = hostCases
			.filter(
				(c) =>
					c.type === 'search' &&
					c.name.startsWith('search engine ') &&
					Object.keys(c.problems).length === 0
			)
			.map((c) => c.name.slice('search engine '.length))
			.sort();
		expect(Object.keys(SEARCH_ENGINES).sort()).toEqual(shared);
	});
});

describe('buildSearchUrl', () => {
	const custom = [
		'https://s.example/find?q=%s',
		'http://s.lan:8080/a/%s/b',
		'https://s.example/?x=1&q=%s&y=2'
	];

	it.each(Object.keys(SEARCH_ENGINES).flatMap((id) => TEXTS.map((t) => [id, t] as const)))(
		'%s: %j keeps the host of the template',
		(id, text) => {
			const url = buildSearchUrl({ engine: id as keyof typeof SEARCH_ENGINES }, text);
			const template = new URL(
				SEARCH_ENGINES[id as keyof typeof SEARCH_ENGINES].replace('%s', 'x')
			);
			const got = new URL(url ?? '');
			expect(got.protocol).toBe('https:');
			expect(got.host).toBe(template.host);
			expect(got.hash).toBe('');
			expect(url).toContain(encodeURIComponent(text));
		}
	);

	it.each(custom.flatMap((u) => TEXTS.map((t) => [u, t] as const)))(
		'custom %s: %j keeps the host of the template',
		(template, text) => {
			const url = buildSearchUrl({ engine: 'custom', url: template }, text);
			expect(new URL(url ?? '').host).toBe(new URL(template.replace('%s', 'x')).host);
			expect(new URL(url ?? '').protocol).toBe(new URL(template.replace('%s', 'x')).protocol);
			expect(url).toBe(template.replace('%s', encodeURIComponent(text)));
		}
	);

	it('defaults to DuckDuckGo', () => {
		expect(buildSearchUrl({}, 'cats')).toBe('https://duckduckgo.com/?q=cats');
		expect(engineTemplate({})).toBe(SEARCH_ENGINES.duckduckgo);
	});

	it('percent-encodes every character that could change the address', () => {
		expect(buildSearchUrl({ engine: 'google' }, 'a&b=c#d%e f')).toBe(
			'https://www.google.com/search?q=a%26b%3Dc%23d%25e%20f'
		);
		expect(buildSearchUrl({ engine: 'bing' }, `it's "x"`)).toBe(
			`https://www.bing.com/search?q=it's%20%22x%22`
		);
		expect(buildSearchUrl({ engine: 'brave' }, 'ñ日')).toBe(
			'https://search.brave.com/search?q=%C3%B1%E6%97%A5'
		);
	});

	it('does not treat "$&" or "$1" in the text as replacement patterns', () => {
		expect(buildSearchUrl({ engine: 'custom', url: 'http://s/?q=%s' }, '$&$1')).toBe(
			'http://s/?q=%24%26%241'
		);
	});

	it('refuses a custom engine without a usable address', () => {
		expect(buildSearchUrl({ engine: 'custom' }, 'x')).toBeNull();
		expect(buildSearchUrl({ engine: 'custom', url: 'javascript:alert(%s)' }, 'x')).toBeNull();
		expect(buildSearchUrl({ engine: 'custom', url: 'http://%s.evil/' }, 'x')).toBeNull();
	});
});
