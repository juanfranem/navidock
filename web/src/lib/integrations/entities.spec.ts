import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import en from '#lib/i18n/en.json';
import es from '#lib/i18n/es.json';
import {
	ACTIVITIES,
	ICONS,
	STATE_KEYS,
	entityStat,
	entityValue,
	formatPosition,
	formatState,
	formatTarget,
	readEntities,
	stateText,
	type Entity
} from './entities.js';

interface Case {
	name: string;
	data: unknown;
	want: unknown;
	ts?: unknown;
}

// The same file the Go tests run (internal/integration/value_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/entities-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared entities cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(15);
	});

	for (const c of cases) {
		it(c.name, () => {
			expect(readEntities(c.data)).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	it('keeps at most 50 rows', () => {
		const items = Array.from({ length: 60 }, (_, i) => ({
			id: `sensor.s${i}`,
			name: `s${i}`,
			status: 'ok',
			kind: 'sensor',
			icon: 'generic'
		}));
		expect(readEntities({ items })?.items).toHaveLength(50);
	});
});

describe('vocabularies', () => {
	it('match the Go lists and every state word has a text in every language', () => {
		expect(STATE_KEYS).toHaveLength(22);
		expect(ICONS).toHaveLength(16);
		expect(ACTIVITIES).toHaveLength(8);
		for (const k of STATE_KEYS) {
			expect(Object.hasOwn(en, `entities.state.${k}`)).toBe(true);
			expect(Object.hasOwn(es, `entities.state.${k}`)).toBe(true);
		}
		for (const k of ACTIVITIES) {
			expect(Object.hasOwn(en, `entities.activity.${k}`)).toBe(true);
			expect(Object.hasOwn(es, `entities.activity.${k}`)).toBe(true);
		}
		expect(en['entities.target']).toBe('target');
		expect(es['entities.target']).toBe('objetivo');
		for (const k of [
			'entities.unavailable',
			'entities.notFound',
			'entities.on',
			'entities.off',
			'entities.list'
		]) {
			expect(Object.hasOwn(en, k)).toBe(true);
			expect(Object.hasOwn(es, k)).toBe(true);
		}
	});
});

describe('formatState', () => {
	it.each([
		['21.5', 'en', '21.5'],
		['21.5', 'es', '21,5'],
		['21.4999', 'en', '21.5'],
		['0.123', 'en', '0.12'],
		['1234.5', 'en', '1,234.5'],
		['-3', 'es', '-3'],
		['1e3', 'en', '1,000'],
		['Work', 'en', 'Work'],
		['', 'en', ''],
		[' 7 ', 'en', '7'],
		['0x10', 'en', '0x10'],
		['Infinity', 'en', 'Infinity'],
		['12:30', 'en', '12:30'],
		['2026-12-07', 'en', '2026-12-07']
	])('%j in %s → %j', (state, locale, want) => {
		expect(formatState(state, locale)).toBe(want);
	});
});

describe('formatTarget and formatPosition', () => {
	const e = (x: Partial<Entity>): Entity => ({
		id: 'climate.x',
		name: 'X',
		status: 'ok',
		kind: 'sensor',
		icon: 'thermostat',
		...x
	});
	it('formats the target with the unit in the locale', () => {
		expect(formatTarget(e({ target: 22.5, unit: '°C' }), 'es')).toBe('22,5 °C');
		expect(formatTarget(e({ target: 22, unit: '°C' }), 'en')).toBe('22 °C');
		expect(formatTarget(e({ target: 22 }), 'en')).toBe('22');
		expect(formatTarget(e({}), 'en')).toBe('');
	});
	it('formats the position as a percent in the locale', () => {
		expect(formatPosition(e({ position: 40 }), 'en')).toBe('40%');
		expect(formatPosition(e({ position: 40 }), 'es').replace(/\s/g, ' ')).toBe('40 %');
		expect(formatPosition(e({}), 'en')).toBe('');
	});
});

describe('entityValue', () => {
	const t = (key: string) => `[${key}]`;
	const row = (e: Partial<Entity>): Entity => ({
		id: 'sensor.x',
		name: 'X',
		status: 'ok',
		kind: 'sensor',
		icon: 'generic',
		...e
	});

	it.each<[Partial<Entity>, string]>([
		[{ state: '21.5', unit: '°C' }, '21,5 °C'],
		[{ state: '3' }, '3'],
		[{ stateKey: 'closed', state: 'off' }, '[entities.state.closed]'],
		[{ state: 'Work' }, 'Work'],
		[{}, '—'],
		[{ status: 'unavailable' }, '[entities.unavailable]'],
		[{ status: 'not_found' }, '[entities.notFound]']
	])('%j → %s', (e, want) => {
		expect(entityValue(row(e), 'es', t)).toBe(want);
	});

	it('translates a state word', () => {
		expect(stateText('closed', (k) => (k === 'entities.state.closed' ? 'Cerrado' : k))).toBe(
			'Cerrado'
		);
	});
});

describe('entityStat', () => {
	const t = (key: string) => `[${key}]`;
	const items: Entity[] = [
		{
			id: 'binary_sensor.door',
			name: 'Door',
			status: 'ok',
			kind: 'binary',
			on: false,
			stateKey: 'closed',
			icon: 'door'
		},
		{
			id: 'sensor.t',
			name: 'Living',
			status: 'ok',
			kind: 'sensor',
			state: '21.5',
			unit: '°C',
			icon: 'temperature'
		}
	];

	it('formats the stat in the locale', () => {
		expect(entityStat({ items }, { value: '21.5', unit: '°C', label: 'Living' }, 'es', t)).toEqual({
			value: '21,5',
			unit: '°C',
			label: 'Living'
		});
	});

	it('shows the first row without a stat', () => {
		expect(entityStat({ items }, undefined, 'en', t)).toEqual({
			value: '[entities.state.closed]',
			label: 'Door'
		});
	});
});
