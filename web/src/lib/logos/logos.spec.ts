import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import ids from './testdata/catalog-ids.json';
import { logoUrl } from './index.js';

const dir = join(import.meta.dirname, 'svg');
const files = readdirSync(dir).sort();
const read = (f: string) => readFileSync(join(dir, f), 'utf8');

/** Integrations without a logo, with the reason (also in SOURCE.md). */
const EXCLUDED = new Set(['gotify', 'wud']);

describe('vendored logos (ADR 0087)', () => {
	it('AC1: one SVG per file, named by a catalog integration id', () => {
		expect(files.length).toBeGreaterThan(0);
		for (const f of files) {
			expect(f).toMatch(/^[a-z0-9]+\.svg$/);
			expect(ids, f).toContain(f.replace(/\.svg$/, ''));
		}
		for (const id of EXCLUDED) expect(files).not.toContain(`${id}.svg`);
	});

	it('AC1: SOURCE.md names the commit and lists exactly the files present', () => {
		const src = readFileSync(join(dir, '..', 'SOURCE.md'), 'utf8');
		expect(src).toMatch(/\b[0-9a-f]{40}\b/);
		const rows = [...src.matchAll(/^\|\s*`([a-z0-9]+\.svg)`\s*\|\s*`([a-z0-9-]+\.svg)`\s*\|/gm)];
		expect(rows.map((r) => r[1]).sort()).toEqual(files);
	});

	it('AC1: LICENSE is the Apache License 2.0', () => {
		const text = readFileSync(join(dir, '..', 'LICENSE'), 'utf8');
		expect(text).toContain('Apache License');
		expect(text).toContain('Version 2.0, January 2004');
	});

	it('AC2: size limits', () => {
		let total = 0;
		for (const f of files) {
			const size = statSync(join(dir, f)).size;
			expect(size, f).toBeLessThanOrEqual(48 * 1024);
			total += size;
		}
		expect(total).toBeLessThan(250 * 1024);
	});

	it('AC2: no active content or loads from another origin', () => {
		for (const f of files) {
			// Comments are not loads; XML namespace declarations (xmlns, xmlns:inkscape,
			// sodipodi, adobe...) are identifiers, not requests, and are allowed.
			const s = read(f).replace(/<!--[\s\S]*?-->/g, '');
			expect(s, f).not.toMatch(/<script/i);
			expect(s, f).not.toMatch(/<foreignObject/i);
			expect(s, f).not.toMatch(/\son[a-z]+\s*=/i);
			expect(s, f).not.toMatch(/(?:xlink:)?href\s*=\s*["']\s*(?:https?:)?\/\//i);
			expect(s, f).not.toMatch(/\ssrc\s*=\s*["']\s*(?:https?:)?\/\//i);
			expect(s, f).not.toMatch(/url\(\s*["']?\s*(?:https?:)?\/\//i);
		}
	});

	it('AC3: logoUrl gives a URL for a logo, never a data URL, and undefined otherwise', () => {
		const url = logoUrl('jellyfin');
		expect(url).toBeTruthy();
		expect(url).not.toMatch(/^data:/);
		expect(logoUrl('nope')).toBeUndefined();
		expect(logoUrl('gotify')).toBeUndefined();
		expect(logoUrl('__proto__')).toBeUndefined();
	});
});
