<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { t } from '#lib/i18n/index.js';
	import type { CountItem } from '#lib/integrations/counts.js';
	import CountNumber from './CountNumber.svelte';

	/**
	 * The `counts` view (ADR 0024): a wrapping grid of large numbers formatted
	 * in the UI locale, each with its label below. A description list, so a
	 * screen reader reads "Movies, 1,234"; big numbers are shown compact
	 * ("1.2M") with the full number for screen readers and as a tooltip. In a
	 * narrow card each item is one row, label left and number right. The list
	 * scrolls inside the card (by keyboard too); its bottom edge fades, so a
	 * row that does not fit is never shown cut in half.
	 */
	let {
		items,
		labelOf,
		title
	}: { items: CountItem[]; labelOf: (item: CountItem) => string; title: string } = $props();
</script>

<!-- A scrolling region must be reachable by keyboard. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="frame" role="region" tabindex="0" aria-label={$t('counts.region', { title })}>
	<dl class="counts" class:single={items.length === 1}>
		{#each items as item, i (i)}
			{@const label = labelOf(item)}
			{@const href = item.url ? safeHref(item.url) : undefined}
			<div class="count">
				<dt class="label" title={label}>
					{#if href}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
						<a {href} target="_blank" rel="noopener noreferrer">{label}</a>
					{:else}
						{label}
					{/if}
				</dt>
				<dd class="value"><CountNumber value={item.value} /></dd>
			</div>
		{/each}
	</dl>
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
	.counts {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(6rem, 1fr));
		gap: 0.5rem 0.75rem;
		margin: 0;
		/* Room under the last row, so it clears the fade when scrolled to. */
		padding-bottom: 0.75rem;
	}
	/* The number above its label; the markup keeps label → number for reading. */
	.count {
		display: flex;
		flex-direction: column-reverse;
		justify-content: flex-end;
		min-width: 0;
	}
	.label,
	.value {
		min-width: 0;
		margin: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.label {
		color: var(--muted);
		font-size: var(--count-label-size, 0.75rem);
	}
	.value {
		font-size: var(--count-size, var(--text-xl));
		font-weight: var(--weight-title);
		font-variant-numeric: tabular-nums;
		line-height: 1.2;
	}
	/* Narrow cards: one row per item, label left and number right, so a
	   2-wide card shows several libraries and numbers are never cut. */
	@container (max-width: 15rem) {
		.counts {
			grid-template-columns: minmax(0, 1fr);
			gap: 0.25rem;
		}
		.counts:not(.single) .count {
			flex-direction: row;
			align-items: baseline;
			justify-content: space-between;
			gap: 0.5rem;
		}
		.counts:not(.single) .label {
			font-size: 0.875rem;
		}
		.counts:not(.single) .value {
			flex-shrink: 0;
			font-size: var(--text-lg);
		}
	}
	/* One figure only (M22i): it is the card's main number, large and centred; a
	   long one shrinks with the card (never past --text-lg) instead of being cut. */
	.counts.single {
		grid-template-columns: minmax(0, 1fr);
		align-content: center;
		justify-items: center;
		text-align: center;
	}
	.counts.single .count {
		align-items: center;
		max-width: 100%;
	}
	:where(.counts.single) {
		--count-size: clamp(var(--text-lg), 22cqi, var(--text-2xl));
		--count-label-size: var(--text-sm);
	}
	.label a {
		color: inherit;
		text-decoration: none;
	}
	.label a:hover,
	.label a:focus-visible {
		text-decoration: underline;
	}
</style>
