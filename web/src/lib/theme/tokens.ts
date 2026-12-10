// Theme tokens (ADR 0009). The defaults must match the var() fallbacks in
// theme.css; theme.spec.ts checks it.

export const TOKENS = [
	'bg',
	'fg',
	'muted',
	'border',
	'cardBg',
	'cardBgHover',
	'iconBg',
	'accent',
	'accentFg',
	'danger',
	'ok'
] as const;
export type Token = (typeof TOKENS)[number];
export const SCHEMES = ['light', 'dark'] as const;
export type Scheme = (typeof SCHEMES)[number];

export type Palette = Partial<Record<Token, string>>;

/**
 * The shape of the interface (ADR 0057): one word per option, the default
 * first. Mirrors styleOptions in internal/config/theme.go; theme.css holds
 * what each word looks like.
 */
export const STYLE_OPTIONS = {
	corners: ['rounded', 'square', 'round'],
	cards: ['flat', 'outline', 'raised', 'glass'],
	buttons: ['solid', 'outline', 'soft'],
	density: ['normal', 'compact', 'roomy'],
	font: ['sans', 'serif', 'mono'],
	background: ['plain', 'gradient', 'aurora', 'dots']
} as const;
export type StyleOption = keyof typeof STYLE_OPTIONS;
export const STYLE_KEYS = Object.keys(STYLE_OPTIONS) as StyleOption[];
export type Style = { [K in StyleOption]?: (typeof STYLE_OPTIONS)[K][number] };

export interface Theme {
	/** Forces a scheme; omitted follows the system. */
	mode?: Scheme;
	light?: Palette;
	dark?: Palette;
	style?: Style;
}

// Brand colours (logo gradient): blue #0d6bff in light, cyan #00c2ff in dark.
const ACCENTS = { accent: '#0d6bff', accentFg: '#ffffff', danger: '#c62828', ok: '#2e7d32' };

export const DEFAULTS: Record<Scheme, Record<Token, string>> = {
	light: {
		bg: '#f6f7f9',
		fg: '#1b1f24',
		muted: '#6b7280',
		border: '#d6d9de',
		cardBg: '#ffffff',
		cardBgHover: '#eef1f5',
		iconBg: '#e6eaf0',
		...ACCENTS
	},
	dark: {
		bg: '#121418',
		fg: '#e6e8eb',
		muted: '#9aa1ab',
		border: '#2c3138',
		cardBg: '#1c2026',
		cardBgHover: '#262b33',
		iconBg: '#2a3038',
		...ACCENTS,
		// Cyan with dark text: 8.9:1, where the blue reaches only 3.5:1 on dark cards.
		accent: '#00c2ff',
		accentFg: '#121418',
		// Lighter red: #c62828 on dark cards is under WCAG AA (4.5:1).
		danger: '#ff7b72'
	}
};

/** The custom property carrying a user colour, e.g. --nd-dark-card-bg. */
export function cssVar(scheme: Scheme, token: Token): string {
	return `--nd-${scheme}-${token.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase())}`;
}
