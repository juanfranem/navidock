<script lang="ts">
	import type { Stat } from '#lib/api/integrations.js';
	import ConditionIcon from './ConditionIcon.svelte';

	/** The `stat` variant (ADR 0017): a large value, its unit, a condition icon and a label. */
	let { stat, row = false }: { stat: Stat; row?: boolean } = $props();
</script>

<div class="stat" class:row>
	<div class="figure">
		{#if stat.condition}<ConditionIcon name={stat.condition} size={row ? '1.25rem' : '2rem'} />{/if}
		<span class="value">{stat.value}</span>{#if stat.unit}<span class="unit">{stat.unit}</span>{/if}
	</div>
	{#if stat.label}<span class="label" title={stat.label}>{stat.label}</span>{/if}
</div>

<style>
	.stat {
		display: grid;
		align-content: center;
		justify-items: center;
		gap: 0.25rem;
		height: 100%;
		min-width: 0;
		text-align: center;
	}
	.figure {
		display: flex;
		max-width: 100%;
		min-width: 0;
		overflow: hidden;
		align-items: center;
		gap: 0.375rem;
	}
	.value {
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		font-size: clamp(1rem, 22cqi, 1.75rem);
		font-weight: 700;
		line-height: 1;
	}
	.unit {
		flex-shrink: 0;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.label {
		max-width: 100%;
		overflow: hidden;
		color: var(--muted);
		font-size: 0.8125rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.row {
		display: flex;
		width: 100%;
		justify-content: space-between;
		gap: 0.75rem;
	}
	/* In a row the value never shrinks or gets cut; the label gives way. */
	.row .figure {
		flex: none;
		max-width: none;
	}
	.row .value {
		overflow: visible;
		font-size: 1rem;
	}
	.row .label {
		flex: 1 1 0;
		min-width: 0;
		order: -1;
		color: inherit;
		font-size: 0.875rem;
	}
	/* Narrow rows (a 1×1 cell): the decorative parts give way before the value,
	   first the label, then the icon, then the value drops a size step. */
	.row {
		container: stat-row / inline-size;
	}
	@container stat-row (max-width: 7rem) {
		.label {
			display: none;
		}
		.figure {
			margin-inline: auto;
		}
	}
	@container stat-row (max-width: 5rem) {
		.figure > :global(.condition) {
			display: none;
		}
	}
	@container stat-row (max-width: 4rem) {
		.figure {
			gap: 0.125rem;
		}
		/* Scale with the row so the whole value fits whatever the font. */
		.row .value {
			font-size: clamp(0.625rem, 22cqi, 0.875rem);
		}
		.unit {
			font-size: clamp(0.5rem, 17cqi, 0.75rem);
		}
	}
</style>
