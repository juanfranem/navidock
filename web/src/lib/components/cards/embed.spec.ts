import { describe, expect, it } from 'vitest';
import { EMBED_REFERRER_POLICY, EMBED_SANDBOX, embedSrc, framesAdded } from './embed.js';

describe('framesAdded', () => {
	const doc = (...urls: string[]) => ({
		boards: [{ sections: [{ cards: urls.map((url) => ({ type: 'embed', options: { url } })) }] }]
	});
	it.each([
		[doc(), doc('https://a.lan/x'), true],
		[doc('https://a.lan/x'), doc('https://a.lan/y'), false],
		[doc('https://a.lan/x'), doc('https://a.lan:8443/'), true],
		[doc('https://a.lan/x'), doc(), false],
		[doc(), doc('javascript:1'), false]
	])('%j -> %j: %s', (before, after, want) => {
		expect(framesAdded(before, after)).toBe(want);
	});
});

describe('embed frame attributes (ADR 0084, #179 = A)', () => {
	it('uses exactly the agreed sandbox and no referrer', () => {
		expect(EMBED_SANDBOX).toBe('allow-scripts allow-same-origin allow-forms allow-popups');
		expect(EMBED_REFERRER_POLICY).toBe('no-referrer');
	});

	it('never lets top navigation, modals or downloads in', () => {
		for (const bad of ['allow-top-navigation', 'allow-modals', 'allow-downloads']) {
			expect(EMBED_SANDBOX.split(' ')).not.toContain(bad);
		}
	});

	it.each([
		['https://grafana.lan:3000/d/a?kiosk', 'https://grafana.lan:3000/d/a?kiosk'],
		['http://10.0.0.5/', 'http://10.0.0.5/']
	])('%s is framed as written', (url, want) => {
		expect(embedSrc(url)).toBe(want);
	});

	it.each([
		undefined,
		'',
		'javascript:alert(1)',
		'data:text/html,<script>1</script>',
		'ftp://a.lan/',
		'https://user:pw@a.lan/',
		'https://a.lan;img-src */'
	])('%s is never put in src', (url) => {
		expect(embedSrc(url)).toBeNull();
	});
});
