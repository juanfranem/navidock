import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';

// ADR 0059: the ring and the line are coloured by theme tokens only, so
// light, dark and custom themes apply (and no colour is hard-coded).
describe.each(['GaugeView.svelte', 'ChartView.svelte'])('%s', (file) => {
	it('has no colour literal', () => {
		const source = readFileSync(new URL(file, import.meta.url), 'utf8');
		expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
		expect(source).not.toMatch(/\b(rgb|rgba|hsl|hsla|oklch|oklab|lab|lch)\(/);
		expect(source).toMatch(/var\(--/);
	});
});
