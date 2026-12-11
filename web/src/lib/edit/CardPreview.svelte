<script lang="ts">
	import IntegrationCard from '#lib/components/cards/IntegrationCard.svelte';
	import { cardComponents } from '#lib/components/cards/registry.js';
	import type { Card, CardVariant, SectionLayout } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import { cardPicture } from '#lib/integrations/cardPictures.js';
	import { valuesState } from '#lib/integrations/values.svelte.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { previewOptions, previewSource } from './preview.js';

	/**
	 * The card as the form describes it, above the fields (M22j): the card's own
	 * body for host cards, the last received value for a saved integration card,
	 * else the card's picture. The box sets what a grid cell of that size sets.
	 */
	let {
		type,
		id,
		w,
		h,
		variant,
		options,
		layout = 'grid'
	}: {
		type: string;
		/** Set when the card is already in the draft (it has values of its own). */
		id?: string;
		w: number;
		h: number;
		variant?: CardVariant;
		options: unknown;
		layout?: SectionLayout;
	} = $props();

	const hasValue = $derived(
		!!id && Object.hasOwn(valuesState.results, id) && !!valuesState.results[id].value
	);
	const source = $derived(
		previewSource({ type, view: catalogState.lookup(type)?.spec.view }, !!id, hasValue)
	);
	const card = $derived<Card>({ id: id ?? 'preview', type, w, h, variant, options });
	const Body = $derived(cardComponents[type]);
	const picture = $derived(cardPicture(type));
	// A list row takes the whole column, as on the board.
	const cols = $derived(layout === 'list' ? 4 : w);
</script>

<div class="preview" role="group" aria-label={$t('edit.preview')} data-source={source}>
	<!-- Same hooks as a board cell, so the shared card styles apply. -->
	<div class="section" data-layout={layout}>
		<div
			class="cell"
			style:--w={cols}
			style:--h={h}
			data-type={type}
			data-variant={variant ?? 'compact'}
			inert
			aria-hidden="true"
		>
			{#if type === 'embed'}
				<!-- A frame would load the page, and the server's CSP allows only saved hosts. -->
				<p class="hint frame">{$t('edit.previewEmbed')}</p>
			{:else if source === 'options' && Body}
				<Body id={card.id} options={previewOptions(type, options)} />
			{:else if source === 'value'}
				<IntegrationCard {card} {layout} frozen />
			{:else if picture}
				<img src={picture} alt="" />
			{/if}
		</div>
	</div>
	{#if source === 'picture'}
		<p class="hint">{$t('edit.previewAfterSaving')}</p>
	{/if}
</div>

<style>
	.preview {
		margin-bottom: 1rem;
		padding: 0.75rem;
		border: 1px dashed var(--border);
		border-radius: var(--radius-md);
	}
	/* Short screens: the fields keep their room; the note below stays visible. */
	.section {
		max-height: 30dvh;
		overflow: hidden;
	}
	.cell {
		width: min(100%, calc(var(--w) / 4 * 100%));
		height: calc(var(--h) * var(--row-h));
		/* Lets the card adapt to its own width, like a cell of the board. */
		container-type: inline-size;
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: contain;
		border-radius: var(--radius-md);
	}
	.frame {
		display: grid;
		height: 100%;
		margin: 0;
		place-items: center;
		text-align: center;
	}
	.hint {
		margin: 0.5rem 0 0;
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
