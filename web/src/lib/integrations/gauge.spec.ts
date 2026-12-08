import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import type { Manifest } from '#lib/api/integrations.js';
import { formatGaugeValue, gaugeLabel, gaugeText, readGauge } from './gauge.js';

interface Case {
	name: string;
	keys?: string[];
	data: unknown;
	want: unknown;
	ts?: unknown;
}

// The same file the Go tests run (internal/integration/gauge_chart_test.go).
const cases = JSON.parse(
	readFileSync(
		new URL('../../../../internal/integration/testdata/gauge-cases.json', import.meta.url),
		'utf8'
	)
) as Case[];

describe('shared gauge cases', () => {
	it('has cases', () => {
		expect(cases.length).toBeGreaterThan(20);
	});

	for (const c of cases) {
		it(c.name, () => {
			const keys = c.keys ?? [];
			const got = readGauge(c.data, (k) => keys.includes(k));
			expect(got).toEqual(c.ts === undefined ? c.want : c.ts);
		});
	}

	it('keeps at most 8 items', () => {
		const items = Array.from({ length: 12 }, (_, i) => ({ label: `L${i}`, percent: i }));
		expect(readGauge({ items }, () => false)?.items).toHaveLength(8);
	});
});

describe('formatGaugeValue', () => {
	it.each([
		[13.1, 'en', '13.1'],
		[13.1, 'es', '13,1'],
		[13.14, 'en', '13.1'],
		[13.16, 'en', '13.2'],
		[0, 'en', '0'],
		[-2.5, 'en', '-2.5'],
		[1234.5, 'en', '1,234.5'],
		[99_999, 'en', '99,999'],
		[1_234_567, 'en', '1.2M'],
		[1_234_567, 'es', '1,2 M']
	])('%d in %s', (n, locale, want) => {
		// ICU separates the compact suffix with a no-break space.
		expect(formatGaugeValue(n, locale).replace(/\u00a0/g, ' ')).toBe(want);
	});
});

describe('gaugeText', () => {
	const nbsp = '\u00a0';
	it('shows the value with its unit, else the percentage', () => {
		expect(gaugeText({ percent: 82, value: 13.1, unit: 'GB' }, 'en')).toBe(`13.1${nbsp}GB`);
		expect(gaugeText({ percent: 82, value: 13.1, unit: 'GB' }, 'es')).toBe(`13,1${nbsp}GB`);
		expect(gaugeText({ percent: 82, value: 7 }, 'en')).toBe('7');
		expect(gaugeText({ percent: 37 }, 'en')).toBe('37%');
		expect(gaugeText({ percent: 37 }, 'es').replace(nbsp, ' ')).toBe('37 %');
	});
});

describe('gaugeLabel', () => {
	const manifest = {
		id: 'demo',
		version: '1',
		contract: 1,
		cards: [],
		i18n: { en: { memory: 'Memory' }, es: { memory: 'Memoria' } }
	} as unknown as Manifest;

	it('uses the label, else the key text in the locale', () => {
		expect(gaugeLabel({ label: 'CPU', percent: 1 }, manifest, 'es')).toBe('CPU');
		expect(gaugeLabel({ labelKey: 'memory', percent: 1 }, manifest, 'es')).toBe('Memoria');
		expect(gaugeLabel({ labelKey: 'memory', percent: 1 }, manifest, 'fr')).toBe('Memory');
	});
});
