<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import type { Card, SectionLayout } from '#lib/config/types.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { pluginId } from '#lib/integrations/views.js';
	import IntegrationCard from './cards/IntegrationCard.svelte';
	import { cardComponents } from './cards/registry.js';

	/**
	 * What fills a board cell: a host card's own body, an integration card, or
	 * the "unsupported" note. Shared by the dashboard and edit mode. `frozen`
	 * (edit mode) reads the last received value and starts nothing: no request,
	 * no reload timer.
	 */
	let {
		card,
		layout = 'grid',
		frozen = false
	}: { card: Card; layout?: SectionLayout; frozen?: boolean } = $props();

	const Body = $derived(cardComponents[card.type]);
</script>

{#if Body}
	<Body id={card.id} options={card.options} />
{:else if catalogState.lookup(card.type) || pluginId(card.type)}
	<IntegrationCard {card} {layout} {frozen} />
{:else}
	{@const text = $t('card.unsupported', { type: card.type })}
	<div class="unsupported" title={text}>{text}</div>
{/if}

<style>
	/* Clamped to whole lines, the full text as a tooltip (1×1 cells are short). */
	.unsupported {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		box-sizing: border-box;
		height: 100%;
		overflow: hidden;
		line-height: 1.2;
		overflow-wrap: anywhere;
		padding: 0.75rem;
		border: 1px dashed var(--muted);
		border-radius: var(--radius-lg);
		color: var(--muted);
		font-size: 0.75rem;
	}
</style>
