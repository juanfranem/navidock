import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import cases from './testdata/cases.json';
import { applyTheme, themeStyle, type ThemeTarget } from './apply.js';
import { DEFAULTS, STYLE_KEYS, STYLE_OPTIONS, TOKENS, cssVar } from './tokens.js';
import { validateTheme } from './validate.js';

describe('validateTheme (shared with Go: testdata/cases.json)', () => {
	it.each(cases.map((c) => [c.name, c] as const))('%s', (_, c) => {
		expect(validateTheme(c.theme)).toEqual(c.problems);
	});
});

describe('themeStyle', () => {
	it('drops values that are not #rrggbb colours', () => {
		expect(themeStyle({ light: { bg: 'url(x)', fg: '#123456;x:y', accent: '#ABCDEF' } })).toEqual({
			mode: undefined,
			vars: { '--nd-light-accent': '#ABCDEF' },
			attrs: {}
		});
	});
	it('follows the system when empty', () => {
		expect(themeStyle(undefined)).toEqual({ mode: undefined, vars: {}, attrs: {} });
	});
	it('names vars per scheme and token', () => {
		expect(
			themeStyle({ mode: 'dark', light: { accent: '#ff0000' }, dark: { cardBgHover: '#000000' } })
		).toEqual({
			mode: 'dark',
			vars: { '--nd-light-accent': '#ff0000', '--nd-dark-card-bg-hover': '#000000' },
			attrs: {}
		});
	});
	it('turns style options into attributes, leaving out defaults and unknown words', () => {
		expect(
			themeStyle({
				style: { corners: 'square', cards: 'flat', font: 'x"]{}' as never, background: 'gradient' }
			}).attrs
		).toEqual({ 'data-nd-corners': 'square', 'data-nd-background': 'gradient' });
	});
});

describe('theme.css style rules', () => {
	const css = readFileSync(new URL('./theme.css', import.meta.url), 'utf8');
	const words = STYLE_KEYS.flatMap((option) =>
		STYLE_OPTIONS[option].slice(1).map((word) => [option, word] as const)
	);
	// :where() keeps the rule as weak as :root, so custom CSS still wins.
	it.each(words)('%s: %s has a rule', (option, word) => {
		expect(css).toContain(`:root:where([data-nd-${option}='${word}']) {`);
	});
});

/** A stand-in for <html> recording what applyTheme does. */
function fakeRoot() {
	const props = new Map<string, string>();
	const attrs = new Map<string, string>();
	const root: ThemeTarget = {
		style: {
			setProperty: (k, v) => void props.set(k, v ?? ''),
			removeProperty: (k) => {
				props.delete(k);
				return '';
			}
		},
		setAttribute: (k, v) => void attrs.set(k, v),
		removeAttribute: (k) => void attrs.delete(k)
	};
	return { root, props, attrs };
}

describe('applyTheme', () => {
	it('sets style attributes, then removes the ones back at their default', () => {
		const { root, attrs } = fakeRoot();
		applyTheme(root, { style: { corners: 'round', font: 'mono' } });
		expect(Object.fromEntries(attrs)).toEqual({
			'data-nd-corners': 'round',
			'data-nd-font': 'mono'
		});
		applyTheme(root, { style: { font: 'serif' } });
		expect(Object.fromEntries(attrs)).toEqual({ 'data-nd-font': 'serif' });
		applyTheme(root, undefined);
		expect(attrs.size).toBe(0);
	});
	it('sets mode and vars, then removes what is no longer there', () => {
		const { root, props, attrs } = fakeRoot();
		props.set('--other', 'x');
		applyTheme(root, { mode: 'light', light: { bg: '#111111', fg: '#222222' } });
		expect(attrs.get('data-theme')).toBe('light');
		expect(Object.fromEntries(props)).toEqual({
			'--other': 'x',
			'--nd-light-bg': '#111111',
			'--nd-light-fg': '#222222'
		});

		applyTheme(root, { dark: { bg: '#333333' } });
		expect(attrs.has('data-theme')).toBe(false);
		expect(Object.fromEntries(props)).toEqual({ '--other': 'x', '--nd-dark-bg': '#333333' });

		applyTheme(root, undefined);
		expect(Object.fromEntries(props)).toEqual({ '--other': 'x' });
	});
});

// Read from disk: Vitest does not process CSS, so a ?raw import comes back empty.
const css = readFileSync(new URL('./theme.css', import.meta.url), 'utf8');

describe('defaults', () => {
	it.each(['light', 'dark'] as const)(
		'%s defaults match the var() fallbacks in theme.css',
		(scheme) => {
			for (const token of TOKENS) {
				const m = css.match(new RegExp(`var\\(${cssVar(scheme, token)}, (#[0-9a-f]{6})\\)`));
				expect(m?.[1], `${scheme}.${token}`).toBe(DEFAULTS[scheme][token]);
			}
		}
	);
});

describe('motion tokens (ADR 0086)', () => {
	it.each(['--motion-fast', '--motion-base', '--motion-slow', '--motion-stagger', '--ease-out'])(
		'defines %s',
		(name) => {
			expect(css).toMatch(new RegExp(`${name}:\\s*[^;]+;`));
		}
	);
	it('zeroes the four durations under prefers-reduced-motion', () => {
		const m = css.match(/@media \(prefers-reduced-motion: reduce\) \{\s*:root \{([^}]*)\}/);
		expect(m?.[1]).toBeTruthy();
		for (const name of ['--motion-fast', '--motion-base', '--motion-slow', '--motion-stagger']) {
			expect(m?.[1]).toMatch(new RegExp(`${name}:\\s*0s;`));
		}
	});
	it('is the only file with a prefers-reduced-motion rule', () => {
		const root = fileURLToPath(new URL('../../', import.meta.url));
		const offenders: string[] = [];
		const walk = (dir: string) => {
			for (const e of readdirSync(dir, { withFileTypes: true })) {
				const p = join(dir, e.name);
				if (e.isDirectory()) walk(p);
				else if (/\.(css|svelte|html)$/.test(e.name) && !p.endsWith('theme.css')) {
					if (readFileSync(p, 'utf8').includes('prefers-reduced-motion')) offenders.push(p);
				}
			}
		};
		walk(root);
		expect(offenders).toEqual([]);
	});
});

describe('style tokens (ADR 0089)', () => {
	it.each([
		'--shadow-1',
		'--shadow-2',
		'--text-xs',
		'--text-sm',
		'--text-md',
		'--text-lg',
		'--text-xl',
		'--text-2xl',
		'--weight-title',
		'--card-surface',
		'--card-backdrop'
	])('defines %s', (name) => {
		expect(css).toMatch(new RegExp(`${name}:\\s*[^;]+;`));
	});
	it('sets tokens from style words only inside :where()', () => {
		const selectors = css.match(/^[^\n{]*data-nd-[^\n{]*(?=\{)/gm) ?? [];
		expect(selectors.length).toBeGreaterThan(0);
		for (const sel of selectors) expect(sel.trim()).toMatch(/^:root:where\(\[data-nd-/);
	});
});

describe('big numbers use the type tokens (AC3)', () => {
	it('CountsView sizes its number with --text-xl', () => {
		const src = readFileSync(
			new URL('../components/cards/CountsView.svelte', import.meta.url),
			'utf8'
		);
		expect(src).toMatch(/\.value \{[^}]*font-size: var\(--count-size, var\(--text-xl\)\)/);
	});

	// M22i AC3: the one main figure of a card is --text-2xl at most, in --weight-title.
	it.each(['StatView', 'CountsView'])('%s sizes a single figure with --text-2xl', (name) => {
		const src = readFileSync(
			new URL(`../components/cards/${name}.svelte`, import.meta.url),
			'utf8'
		);
		expect(src).toMatch(/clamp\(.*var\(--text-2xl\)\)/);
	});
	it('StatView weighs its figure with --weight-title', () => {
		const src = readFileSync(
			new URL('../components/cards/StatView.svelte', import.meta.url),
			'utf8'
		);
		expect(src).toMatch(/:where\(\.value\) \{[^}]*font-weight: var\(--weight-title\)/);
	});
});
