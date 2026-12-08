// Client-side mirror of the theme rules in internal/config/theme.go
// (ADR 0009); testdata/cases.json keeps both sides in sync.
import { SCHEMES, STYLE_OPTIONS, TOKENS, type StyleOption } from './tokens.js';

export const COLOR = /^#[0-9a-fA-F]{6}$/;
const KEYS = new Set<string>(['mode', 'style', ...SCHEMES]);
const TOKEN_SET = new Set<string>(TOKENS);

const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);

/** Problems keyed by path inside the theme (e.g. "dark.bg"); {} when valid. */
export function validateTheme(theme: Record<string, unknown>): Record<string, string> {
	const p: Record<string, string> = {};
	for (const k of Object.keys(theme)) if (!KEYS.has(k)) p[k] = 'unknown_field';
	const mode = theme.mode;
	if (mode !== undefined && mode !== '' && mode !== 'light' && mode !== 'dark') {
		p.mode = 'invalid_format';
	}
	for (const scheme of SCHEMES) {
		const palette = theme[scheme];
		if (palette === undefined || palette === null) continue; // Go ignores null too
		if (!isObject(palette)) {
			p[scheme] = 'invalid_format';
			continue;
		}
		for (const [k, v] of Object.entries(palette)) {
			if (!TOKEN_SET.has(k)) p[`${scheme}.${k}`] = 'unknown_field';
			else if (v !== '' && (typeof v !== 'string' || !COLOR.test(v))) {
				p[`${scheme}.${k}`] = 'invalid_format';
			}
		}
	}
	const style = theme.style;
	if (style !== undefined && style !== null) {
		if (!isObject(style)) p.style = 'invalid_format';
		else {
			for (const [k, v] of Object.entries(style)) {
				if (!Object.hasOwn(STYLE_OPTIONS, k)) p[`style.${k}`] = 'unknown_field';
				else if (v !== '' && !isStyleValue(k as StyleOption, v)) {
					p[`style.${k}`] = 'invalid_format';
				}
			}
		}
	}
	return p;
}

/** Whether v is one of the words of a style option. */
export function isStyleValue(option: StyleOption, v: unknown): boolean {
	return (STYLE_OPTIONS[option] as readonly unknown[]).includes(v);
}
