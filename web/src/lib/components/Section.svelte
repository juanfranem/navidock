<script lang="ts">
	import type { Section } from '#lib/config/types.js';
	import Glyph from '#lib/icons/Glyph.svelte';
	import CardBody from './CardBody.svelte';

	let { section, span, first = 0 }: { section: Section; span: number; first?: number } = $props();

	const columns = $derived(4 * span);
</script>

<section
	class="section"
	style:--span={span}
	data-layout={section.layout ?? 'grid'}
	data-testid="section"
>
	{#if section.title}
		<h2>
			{#if section.icon}<Glyph id={section.icon} size={20} />{/if}
			<span>{section.title}</span>
		</h2>
	{/if}
	<div class="cards" style:--cols={columns}>
		{#each section.cards as card, i (card.id)}
			<div
				class="cell"
				style:--w={Math.min(card.w, columns)}
				style:--h={card.h}
				style:--i={first + i}
				data-type={card.type}
				data-variant={card.variant ?? 'compact'}
				data-testid="card"
			>
				<CardBody {card} layout={section.layout ?? 'grid'} />
			</div>
		{/each}
	</div>
</section>

<style>
	.section {
		grid-column: span var(--span);
		min-width: 0;
	}
	h2 {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin: 0 0 0.5rem;
		font-size: var(--text-lg);
		font-weight: var(--weight-title);
	}
	.cards {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		grid-auto-rows: var(--row-h);
		gap: var(--gap);
	}
	.cell {
		grid-column: span var(--w);
		grid-row: span var(--h);
		min-width: 0;
		/* Lets cards adapt to their own width (narrow cells stack). */
		container-type: inline-size;
		/* Staggered entrance (ADR 0086): only when the cell is created, and 12 steps at most. */
		animation: enter var(--motion-slow) var(--ease-out) backwards;
		animation-delay: calc(min(var(--i, 0), 12) * var(--motion-stagger));
	}
	@keyframes enter {
		from {
			opacity: 0;
			transform: translateY(0.5rem);
		}
	}
</style>
