<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import {
		chartSummary,
		formatChartValue,
		sparkPath,
		type ChartSeries
	} from '#lib/integrations/chart.js';
	import { relativeTime } from '#lib/integrations/views.js';

	/**
	 * The `chart` view (ADR 0059): one row per series, with its name, the last
	 * reading and a small inline SVG line (x by time, broken at holes). The
	 * drawing is hidden from assistive technology; each row carries a hidden
	 * sentence with the last, lowest and highest reading and since when. A row
	 * without numbers shows a dash and no line.
	 */
	let {
		series,
		labelOf,
		title,
		now
	}: {
		series: ChartSeries[];
		labelOf: (s: ChartSeries) => string;
		title: string;
		now: number;
	} = $props();

	const WIDTH = 100;
	const HEIGHT = 28;
	const withUnit = (n: number, unit: string | undefined) =>
		unit ? `${formatChartValue(n, $locale)}\u00a0${unit}` : formatChartValue(n, $locale);
</script>

<!-- A scrolling region must be reachable by keyboard. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="frame" role="region" tabindex="0" aria-label={$t('chart.region', { title })}>
	<ul class="charts">
		{#each series as s, i (i)}
			{@const name = labelOf(s) || title}
			{@const sum = chartSummary(s.points)}
			{@const paths = sparkPath(s.points, s.min, s.max, WIDTH, HEIGHT)}
			<li class="chart" data-testid="chart-series">
				<span class="name" title={name}>{name}</span>
				<span class="last" data-testid="chart-last">{sum ? withUnit(sum.last, s.unit) : '—'}</span>
				{#if paths.length > 0}
					<svg
						class="line"
						viewBox="0 -2 {WIDTH} {HEIGHT + 4}"
						preserveAspectRatio="none"
						aria-hidden="true"
						data-testid="chart-line"
					>
						{#each paths as d, k (k)}<path {d} />{/each}
					</svg>
				{/if}
				<span class="sr-only" data-testid="chart-summary">
					{#if sum}
						{$t('chart.summary', {
							last: withUnit(sum.last, s.unit),
							low: withUnit(sum.low, s.unit),
							high: withUnit(sum.high, s.unit),
							since: relativeTime(sum.since, now, $locale)
						})}
					{:else}
						{$t('chart.noData')}
					{/if}
				</span>
			</li>
		{/each}
	</ul>
</div>

<style>
	/* The layout follows the card's width, not the window's. */
	.frame {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		container-type: inline-size;
		mask-image: linear-gradient(to bottom, #000 calc(100% - 0.75rem), transparent);
	}
	.frame:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.charts {
		display: grid;
		gap: 0.625rem;
		margin: 0;
		padding: 0 0 0.75rem;
		list-style: none;
	}
	.chart {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: baseline;
		gap: 0.125rem 0.5rem;
		min-width: 0;
	}
	.name {
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.last {
		font-size: 1.125rem;
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		line-height: 1.2;
		white-space: nowrap;
	}
	.line {
		grid-column: 1 / -1;
		width: 100%;
		height: 1.75rem;
		overflow: visible;
		fill: none;
		stroke: var(--accent);
		stroke-width: 1.5;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.line path {
		vector-effect: non-scaling-stroke;
	}
	/* Narrow cards: name and value on one line, the line below, smaller. */
	@container (max-width: 15rem) {
		.last {
			font-size: 1rem;
		}
		.line {
			height: 1.375rem;
		}
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
