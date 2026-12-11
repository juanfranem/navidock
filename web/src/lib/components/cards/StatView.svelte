<script lang="ts">
	import type { Stat } from '#lib/api/integrations.js';
	import { NumberTween, decimalsOf } from '#lib/motion/tweened.svelte.js';
	import ConditionIcon from './ConditionIcon.svelte';

	/** The `stat` variant (ADR 0017): a large value, its unit, a condition icon and a label. */
	let { stat, row = false }: { stat: Stat; row?: boolean } = $props();

	// A plain number glides to its next value; any other text just changes (ADR 0086).
	const decimals = $derived(decimalsOf(stat.value));
	// The first value is shown as is, so reading the prop once is intended.
	// svelte-ignore state_referenced_locally
	const tween = new NumberTween(Number(stat.value));
	$effect(() => {
		if (decimals !== undefined) tween.to(Number(stat.value));
	});
	const moving = $derived(decimals !== undefined && tween.value !== Number(stat.value));
	const shown = $derived(moving ? tween.value.toFixed(decimals) : stat.value);
</script>

<div class="stat" class:row class:long={stat.value.length > 6}>
	<div class="figure">
		{#if stat.condition}<ConditionIcon name={stat.condition} size={row ? '1.25rem' : '2rem'} />{/if}
		{#if moving}<span class="value" title={stat.value}>
				<span aria-hidden="true">{shown}</span><span class="sr-only">{stat.value}</span>
			</span>{:else}<span class="value">{stat.value}</span>{/if}{#if stat.unit}<span class="unit">
				{stat.unit}
			</span>{/if}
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
	/* Text flow, not a flex row: a long figure wraps and the unit follows its
	   last line instead of being cut. */
	.figure {
		max-width: 100%;
		min-width: 0;
		overflow: hidden;
		line-height: 1.1;
	}
	.figure > :global(*) {
		vertical-align: middle;
	}
	.figure > :global(* + *) {
		margin-inline-start: 0.375rem;
	}
	/* :where keeps these overridable from Custom CSS (ADR 0089). */
	:where(.value) {
		min-width: 0;
		max-width: 100%;
		/* A long figure breaks onto a second line (and the unit onto its own)
		   rather than being cut with an ellipsis. */
		overflow-wrap: anywhere;
		/* The main figure of the card (M22i): grows with the card up to --text-2xl
		   and shrinks to 0.75rem before it wraps. */
		font-size: clamp(0.75rem, 22cqi, var(--text-2xl));
		font-weight: var(--weight-title);
		font-variant-numeric: tabular-nums;
		line-height: 1.1;
	}
	/* More than six characters: smaller with the tile's width, down to 0.625rem, so a 1×1 tile can hold
	   the figure on two lines with its unit and label. */
	:where(.long .value) {
		font-size: clamp(0.625rem, 14cqi, var(--text-2xl));
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
	.unit {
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
		display: flex;
		flex: none;
		align-items: center;
		gap: 0.375rem;
		max-width: none;
	}
	.row .figure > :global(*) {
		margin-inline-start: 0;
	}
	.row .value {
		overflow: visible;
		white-space: nowrap;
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
