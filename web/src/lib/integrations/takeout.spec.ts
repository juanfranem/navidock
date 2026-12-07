import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { MAX_TAKEOUT_BYTES, mergeChannels, parseTakeout, readTakeout } from './takeout.js';

// Channel ids and titles are invented (UC + 22 characters).
const A = 'UCnavidockTestChannelA01';
const B = 'UCnavidockTestChannelA02';
const C = 'UCnavidockTestChannelA03';

const fixture = (name: string) =>
	readFileSync(new URL(`./testdata/${name}`, import.meta.url), 'utf8');

describe('parseTakeout', () => {
	it('reads the English export', () => {
		expect(parseTakeout(fixture('takeout-en.csv'))).toEqual({ ids: [A, B, C], skipped: 0 });
	});

	it('reads the Spanish export (BOM, CRLF, multi-line field, duplicate)', () => {
		const text = fixture('takeout-es.csv');
		expect(text.charCodeAt(0)).toBe(0xfeff);
		expect(text).toContain('\r\n');
		expect(parseTakeout(text)).toEqual({ ids: [A, B, C], skipped: 0 });
	});

	it('finds the id by content, whatever the column order or header', () => {
		const text = `Título,Identificador\n"x, y",${B}\nz, ${A} \n`;
		expect(parseTakeout(text)).toEqual({ ids: [B, A], skipped: 0 });
	});

	it('works without a header row, BOM included', () => {
		expect(parseTakeout(`\uFEFF${A},u,t\r\n${B},u,t`)).toEqual({ ids: [A, B], skipped: 0 });
	});

	it('counts later rows without an id as skipped and ignores blank lines', () => {
		const text = `Channel Id,Channel Url,Channel Title\n${A},u,t\n\nUCshort,u,t\n@handle,u,t\n${B},u,t\n`;
		expect(parseTakeout(text)).toEqual({ ids: [A, B], skipped: 2 });
	});

	it('does not take ids that only appear inside a longer cell', () => {
		const text = `Channel Id,Channel Url\nx,http://www.youtube.com/channel/${A}\n`;
		expect(() => parseTakeout(text)).toThrow('no_ids');
	});

	it.each([
		['empty', ''],
		['not a Takeout file', 'name,age\nalice,3\n'],
		['wrong id length', `UC${'a'.repeat(21)},u\n`],
		['an unterminated quote', `"${A},u\n`]
	])('fails with no_ids for %s', (_, text) => {
		expect(() => parseTakeout(text)).toThrow('no_ids');
	});
});

describe('mergeChannels', () => {
	it('appends new ids after the current rows, dropping blank rows', () => {
		expect(mergeChannels(['', B, '  '], [A, B, C], 50)).toEqual({
			rows: [B, A, C],
			added: 2,
			duplicates: 1,
			overflow: 0
		});
	});

	it('treats a channel address of the same id as already listed', () => {
		const rows = [`https://www.youtube.com/channel/${A}`, `youtube.com/channel/${B}/videos`];
		expect(mergeChannels(rows, [A, B, C], 50)).toEqual({
			rows: [...rows, C],
			added: 1,
			duplicates: 2,
			overflow: 0
		});
	});

	it('stops at the limit and reports the rest', () => {
		const ids = Array.from(
			{ length: 52 },
			(_, i) => `UCnavidockTestChannel${String(i).padStart(3, '0')}`
		);
		const r = mergeChannels([A], ids, 50);
		expect(r.rows).toHaveLength(50);
		expect(r.rows[0]).toBe(A);
		expect(r.rows[49]).toBe(ids[48]);
		expect(r).toMatchObject({ added: 49, duplicates: 0, overflow: 3 });
	});

	it('never removes or reorders rows already over the limit', () => {
		expect(mergeChannels([C, B, A], [A], 2)).toEqual({
			rows: [C, B, A],
			added: 0,
			duplicates: 1,
			overflow: 0
		});
		expect(mergeChannels([C, B], [A], 2)).toMatchObject({ rows: [C, B], overflow: 1 });
	});
});

describe('readTakeout', () => {
	it('reads a file in the browser', async () => {
		const file = new File([fixture('takeout-en.csv')], 'subscriptions.csv', { type: 'text/csv' });
		await expect(readTakeout(file)).resolves.toEqual({ ids: [A, B, C], skipped: 0 });
	});

	it('refuses a file over 1 MiB without reading it', async () => {
		const file = new File(['x'], 'big.csv');
		Object.defineProperty(file, 'size', { value: MAX_TAKEOUT_BYTES + 1 });
		file.text = () => Promise.reject(new Error('read'));
		await expect(readTakeout(file)).rejects.toThrow('too_large');
		expect(MAX_TAKEOUT_BYTES).toBe(1 << 20);
	});

	it('reports an unreadable file', async () => {
		const file = new File(['x'], 'x.csv');
		file.text = () => Promise.reject(new Error('gone'));
		await expect(readTakeout(file)).rejects.toThrow('unreadable');
	});
});
