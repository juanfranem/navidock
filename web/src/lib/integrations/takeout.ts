// Google Takeout subscriptions.csv import for the YouTube card (M7f). The
// file is read in the browser only; just the channel ids are kept, and they
// reach the server as ordinary card options when the card is saved. Loaded
// with import() when a file is chosen, so it is not part of the initial JS.

/** Larger files are refused before reading (a real export is a few kB). */
export const MAX_TAKEOUT_BYTES = 1 << 20;

const CHANNEL_ID = /^UC[A-Za-z0-9_-]{22}$/;
const CHANNEL_URL = /(?:^|\/)channel\/(UC[A-Za-z0-9_-]{22})(?:[/?#]|$)/;

export type TakeoutError = 'too_large' | 'no_ids' | 'unreadable';

export interface Takeout {
	/** Channel ids in file order, without repeats. */
	ids: string[];
	/** Non-empty rows after the first that hold no channel id. */
	skipped: number;
}

export interface Merge {
	rows: string[];
	added: number;
	/** Ids that were already listed. */
	duplicates: number;
	/** Ids left out because the list was full. */
	overflow: number;
}

/** Splits RFC 4180 CSV into rows of cells (quotes, "" escapes, CRLF or LF). */
function csvRows(text: string): string[][] {
	const rows: string[][] = [];
	let row: string[] = [];
	let cell = '';
	let quoted = false;
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c !== '"') cell += c;
			else if (text[i + 1] === '"') {
				cell += '"';
				i++;
			} else quoted = false;
		} else if (c === '"') quoted = true;
		else if (c === ',') {
			row.push(cell);
			cell = '';
		} else if (c === '\n' || c === '\r') {
			if (c === '\r' && text[i + 1] === '\n') i++;
			row.push(cell);
			rows.push(row);
			row = [];
			cell = '';
		} else cell += c;
	}
	if (cell !== '' || row.length > 0) rows.push([...row, cell]);
	return rows;
}

/**
 * Reads the channel ids of a Takeout subscriptions.csv. The id column is
 * found by content, not by header text, so localised exports work too.
 * Throws Error('no_ids') when the file holds none.
 */
export function parseTakeout(text: string): Takeout {
	const seen = new Set<string>();
	let skipped = 0;
	csvRows(text.replace(/^\uFEFF/, '')).forEach((cells, i) => {
		const id = cells.map((c) => c.trim()).find((c) => CHANNEL_ID.test(c));
		if (id) seen.add(id);
		else if (i > 0 && cells.some((c) => c.trim() !== '')) skipped++;
	});
	if (seen.size === 0) throw new Error('no_ids');
	return { ids: [...seen], skipped };
}

/** The channel id a list row names, if it is an id or a channel address. */
function rowId(row: string): string | undefined {
	const s = row.trim();
	return CHANNEL_ID.test(s) ? s : CHANNEL_URL.exec(s)?.[1];
}

/** Appends the ids not yet listed to the non-blank rows, up to max rows. */
export function mergeChannels(current: string[], ids: string[], max: number): Merge {
	const rows = current.filter((r) => r.trim() !== '');
	const listed = new Set(rows.map(rowId));
	let added = 0;
	let duplicates = 0;
	let overflow = 0;
	for (const id of ids) {
		if (listed.has(id)) duplicates++;
		else if (rows.length >= max) overflow++;
		else {
			rows.push(id);
			listed.add(id);
			added++;
		}
	}
	return { rows, added, duplicates, overflow };
}

/** Reads a chosen file in the browser. Throws Error(TakeoutError). */
export async function readTakeout(file: File): Promise<Takeout> {
	if (file.size > MAX_TAKEOUT_BYTES) throw new Error('too_large');
	let text: string;
	try {
		text = await file.text();
	} catch {
		throw new Error('unreadable');
	}
	return parseTakeout(text);
}
