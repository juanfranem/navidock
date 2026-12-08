<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale } from '#lib/i18n/index.js';
	import { formatCount, type CountItem } from '#lib/integrations/counts.js';

	/**
	 * The `counts` view (ADR 0024): a wrapping grid of large numbers formatted
	 * in the UI locale, each with its label below. A description list, so a
	 * screen reader reads "Movies, 1,234"; big numbers are shown compact
	 * ("1.2M") with the full number for screen readers and as a tooltip. In a
	 * narrow card each item is one row, label left and number right.
	 */
	let { items, labelOf }: { items: CountItem[]; labelOf: (item: CountItem) => string } = $props();
</script>

<div class="frame">
	<dl class="counts">
		{#each items as item, i (i)}
			{@const label = labelOf(item)}
			{@const n = formatCount(item.value, $locale)}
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
				{#if n.short === n.full}
					<dd class="value">{n.full}</dd>
				{:else}
					<dd class="value" title={n.full}>
						<span aria-hidden="true">{n.short}</span><span class="sr-only">{n.full}</span>
					</dd>
				{/if}
			</div>
		{/each}
	</dl>
</div>

<style>
	/* The layout follows the card's width, not the window's. */
	.frame {
		container-type: inline-size;
	}
	.counts {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(6rem, 1fr));
		gap: 0.5rem 0.75rem;
		margin: 0;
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
		font-size: 0.75rem;
	}
	/* Narrow cards: one row per item, label left and number right, so a
	   2-wide card shows several libraries and numbers are never cut. */
	@container (max-width: 15rem) {
		.counts {
			grid-template-columns: minmax(0, 1fr);
			gap: 0.25rem;
		}
		.count {
			flex-direction: row;
			align-items: baseline;
			justify-content: space-between;
			gap: 0.5rem;
		}
		.label {
			font-size: 0.875rem;
		}
		.value {
			flex-shrink: 0;
			font-size: 1rem;
		}
	}
	.label a {
		color: inherit;
		text-decoration: none;
	}
	.label a:hover,
	.label a:focus-visible {
		text-decoration: underline;
	}
	.value {
		font-size: 1.375rem;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
		line-height: 1.2;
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
