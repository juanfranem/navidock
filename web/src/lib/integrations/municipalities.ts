/**
 * The Spanish municipality list the AEMET card forms search by name (M13c):
 * GET /api/integrations/aemet/municipalities, a tab-separated text of
 * 2-digit province lines and 5-digit municipality lines (see
 * internal/integration/aemet/README.md). Loaded only when a form that needs
 * it opens; never part of the initial bundle.
 */

export interface Municipality {
	/** The 5-digit INE code, what the card stores. */
	code: string;
	name: string;
	province: string;
	/** `name` without accents and case, to search in. */
	key: string;
}

export const MUNICIPALITY_CODE = /^[0-9]{5}$/;

/** Lowercase, without accents, single-spaced: what searches compare. */
export function normalize(s: string): string {
	return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replace(/\s+/g, ' ').trim();
}

/** Parses the list; lines it does not understand are skipped. */
export function parseMunicipalities(tsv: string): Municipality[] {
	const provinces = new Map<string, string>();
	const out: Municipality[] = [];
	for (const line of tsv.split('\n')) {
		const tab = line.indexOf('\t');
		if (tab < 0) continue;
		const code = line.slice(0, tab);
		const name = line.slice(tab + 1).trim();
		if (!name) continue;
		if (/^[0-9]{2}$/.test(code)) provinces.set(code, name);
		else if (MUNICIPALITY_CODE.test(code)) {
			out.push({
				code,
				name,
				province: provinces.get(code.slice(0, 2)) ?? '',
				key: normalize(name)
			});
		}
	}
	return out;
}

/**
 * Municipalities whose name contains every word of `query` (accents and case
 * ignored): names that start with the query first, then names with a word
 * that starts with it, then the rest; each group in name order.
 */
export function searchMunicipalities(
	list: readonly Municipality[],
	query: string,
	limit = 8
): Municipality[] {
	const q = normalize(query);
	if (!q) return [];
	const words = q.split(' ');
	const ranked: { m: Municipality; rank: number }[] = [];
	for (const m of list) {
		if (!words.every((w) => m.key.includes(w))) continue;
		const rank = m.key.startsWith(q)
			? 0
			: m.key.includes(' ' + q) || m.key.includes('/' + q)
				? 1
				: 2;
		ranked.push({ m, rank });
	}
	ranked.sort((a, b) => a.rank - b.rank || a.m.key.localeCompare(b.m.key, 'es'));
	return ranked.slice(0, limit).map((r) => r.m);
}

/** "Madrid (Madrid)": how a picked municipality is shown. */
export function label(m: Municipality): string {
	return m.province && normalize(m.province) !== m.key ? `${m.name} (${m.province})` : m.name;
}

/** GET the list; null on any failure. Never throws. */
export async function loadMunicipalities(
	fetcher: typeof fetch = fetch
): Promise<Municipality[] | null> {
	try {
		const res = await fetcher('/api/integrations/aemet/municipalities');
		if (!res.ok) return null;
		const list = parseMunicipalities(await res.text());
		return list.length > 0 ? list : null;
	} catch {
		return null;
	}
}
