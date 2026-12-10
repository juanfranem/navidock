import { isGlyphId, type GlyphId } from '#lib/icons/glyphs.js';
import { logoUrl } from './index.js';

export type LogoKind =
	| { kind: 'logo'; url: string }
	| { kind: 'glyph'; glyph: GlyphId }
	| { kind: 'letter'; letter: string };

/**
 * What stands for a service: its logo, else the glyph of its category, else
 * the first letter of its name (a plugin has no category).
 */
export function logoKind(m: { id: string; category?: string; name: string }): LogoKind {
	const url = logoUrl(m.id);
	if (url) return { kind: 'logo', url };
	if (m.category && isGlyphId(m.category)) return { kind: 'glyph', glyph: m.category };
	return { kind: 'letter', letter: [...m.name.trim()][0]?.toUpperCase() ?? '?' };
}
