// Applies a theme to <html> through the CSSOM: a data-theme attribute for a
// forced scheme and one custom property per colour override. theme.css maps
// them onto the tokens the components use. No <style> element is created, so
// the CSP (style-src-elem 'self') is unchanged (ADR 0009).
import { SCHEMES, TOKENS, cssVar, type Scheme, type Theme } from './tokens.js';
import { COLOR } from './validate.js';

export interface ThemeTarget {
	style: Pick<CSSStyleDeclaration, 'setProperty' | 'removeProperty'>;
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
}

export function themeStyle(theme: Theme | undefined): {
	mode: Scheme | undefined;
	vars: Record<string, string>;
} {
	const vars: Record<string, string> = {};
	for (const scheme of SCHEMES) {
		for (const token of TOKENS) {
			const value = theme?.[scheme]?.[token];
			// Checked again here so an unsaved value can never reach CSS as anything
			// but a colour.
			if (value && COLOR.test(value)) vars[cssVar(scheme, token)] = value;
		}
	}
	return { mode: theme?.mode, vars };
}

// The vars set last time, per target, so stale ones can be removed.
const applied = new WeakMap<ThemeTarget, string[]>();

export function applyTheme(root: ThemeTarget, theme: Theme | undefined): void {
	const { mode, vars } = themeStyle(theme);
	if (mode) root.setAttribute('data-theme', mode);
	else root.removeAttribute('data-theme');
	for (const name of applied.get(root) ?? []) {
		if (!(name in vars)) root.style.removeProperty(name);
	}
	for (const [name, value] of Object.entries(vars)) root.style.setProperty(name, value);
	applied.set(root, Object.keys(vars));
}
