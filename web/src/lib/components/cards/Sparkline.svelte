<script lang="ts">
	import { sparklinePath } from '#lib/integrations/sparkline.js';

	/**
	 * A small trend line of a series the card's value already holds (M22i).
	 * Decoration: the number next to it carries the meaning, so it is hidden from
	 * screen readers. Nothing is drawn for fewer than two readings.
	 */
	let {
		points,
		width = 48,
		height = 16
	}: { points: readonly (number | null)[]; width?: number; height?: number } = $props();
	const d = $derived(sparklinePath(points, width, height));
</script>

{#if d}
	<svg
		class="sparkline"
		viewBox="0 0 {width} {height}"
		{width}
		{height}
		aria-hidden="true"
		data-testid="sparkline"
	>
		<path {d} />
	</svg>
{/if}

<style>
	:where(.sparkline) {
		flex: none;
		color: var(--accent);
	}
	:where(.sparkline path) {
		fill: none;
		stroke: currentColor;
		stroke-width: 1.5;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
</style>
