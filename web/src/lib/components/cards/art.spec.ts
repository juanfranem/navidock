import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

// M22i AC5: text on a card backdrop keeps 4.5:1 whatever the cover is. The
// veil is the card colour at VEIL percent over the cover, and the secondary
// text colour is FG_MIX percent of the text colour; both read from the card's CSS.
const css = readFileSync(new URL('./IntegrationCard.svelte', import.meta.url), 'utf8');
const VEIL = Number(/--card-art-veil: color-mix\(in srgb, var\(--card-bg\) (\d+)%/.exec(css)?.[1]);
const FG_MIX = Number(/--muted: color-mix\(in srgb, var\(--fg\) (\d+)%/.exec(css)?.[1]);

type RGB = [number, number, number];
const hex = (h: string): RGB => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as RGB;
const mix = (a: RGB, b: RGB, pct: number): RGB =>
	a.map((v, i) => (v * pct + b[i] * (100 - pct)) / 100) as RGB;
const lum = ([r, g, b]: RGB) => {
	const f = (c: number) => ((c /= 255) <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
	return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
};
const ratio = (a: RGB, b: RGB) => {
	const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
	return (hi + 0.05) / (lo + 0.05);
};

describe('backdrop contrast', () => {
	it('reads the veil and the text mix from the CSS', () => {
		expect(VEIL).toBeGreaterThan(0);
		expect(FG_MIX).toBeGreaterThan(0);
	});

	// The theme's own defaults (theme.css).
	const themes = {
		light: { fg: hex('#1b1f24'), card: hex('#ffffff') },
		dark: { fg: hex('#e6e8eb'), card: hex('#1c2026') }
	};
	const covers: Record<string, RGB> = {
		black: [0, 0, 0],
		white: [255, 255, 255],
		grey: [128, 128, 128]
	};

	for (const [name, { fg, card }] of Object.entries(themes)) {
		for (const [cname, cover] of Object.entries(covers)) {
			it(`${name} theme on a ${cname} cover`, () => {
				const behind = mix(card, cover, VEIL);
				expect(ratio(fg, behind)).toBeGreaterThanOrEqual(4.5);
				expect(ratio(mix(fg, card, FG_MIX), behind)).toBeGreaterThanOrEqual(4.5);
			});
		}
	}
});
