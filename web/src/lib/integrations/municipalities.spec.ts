import { describe, expect, it } from 'vitest';
import {
	label,
	loadMunicipalities,
	normalize,
	parseMunicipalities,
	searchMunicipalities
} from './municipalities.js';

const TSV = [
	'11\tCádiz',
	'28\tMadrid',
	'41\tSevilla',
	'11012\tCádiz',
	'11020\tSan Fernando',
	'28079\tMadrid',
	'28080\tVilla de Madrid Norte',
	'41091\tSevilla',
	'41999\tAlcalá de Guadaíra',
	'28005\tAlcalá de Henares',
	'bad line',
	'123\tTooShort',
	'41998\t'
].join('\n');

describe('municipalities', () => {
	const list = parseMunicipalities(TSV);

	it('parses provinces and municipalities and skips bad lines', () => {
		expect(list.map((m) => m.code)).toEqual([
			'11012',
			'11020',
			'28079',
			'28080',
			'41091',
			'41999',
			'28005'
		]);
		expect(list[2]).toMatchObject({ name: 'Madrid', province: 'Madrid', key: 'madrid' });
	});

	it('normalizes accents, case and spaces', () => {
		expect(normalize('  CÁDIZ  de  la ÑU ')).toBe('cadiz de la nu');
	});

	it('finds by name without accents or case, best matches first', () => {
		expect(searchMunicipalities(list, 'madrid').map((m) => m.code)).toEqual(['28079', '28080']);
		expect(searchMunicipalities(list, 'CADIZ').map((m) => m.code)).toEqual(['11012']);
		expect(searchMunicipalities(list, 'alcala de').map((m) => m.code)).toEqual(['41999', '28005']);
		expect(searchMunicipalities(list, 'fernando')[0]?.code).toBe('11020');
		expect(searchMunicipalities(list, 'villa norte')[0]?.code).toBe('28080');
		expect(searchMunicipalities(list, '')).toEqual([]);
		expect(searchMunicipalities(list, 'zzz')).toEqual([]);
		expect(searchMunicipalities(list, 'a', 3)).toHaveLength(3);
	});

	it('labels a municipality with its province unless they are the same', () => {
		expect(label(list[1])).toBe('San Fernando (Cádiz)');
		expect(label(list[2])).toBe('Madrid');
	});

	it('loads the list and never throws', async () => {
		const ok = (() => Promise.resolve(new Response(TSV))) as typeof fetch;
		expect(await loadMunicipalities(ok)).toHaveLength(7);
		const status = (() => Promise.resolve(new Response('x', { status: 500 }))) as typeof fetch;
		expect(await loadMunicipalities(status)).toBeNull();
		const down = (() => Promise.reject(new Error('offline'))) as typeof fetch;
		expect(await loadMunicipalities(down)).toBeNull();
		const empty = (() => Promise.resolve(new Response(''))) as typeof fetch;
		expect(await loadMunicipalities(empty)).toBeNull();
	});
});
