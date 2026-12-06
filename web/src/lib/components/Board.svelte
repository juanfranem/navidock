<script lang="ts">
	import { boardColumns } from '#lib/config/layout.js';
	import type { Board } from '#lib/config/types.js';
	import Section from './Section.svelte';

	let { board }: { board: Board } = $props();

	// Start from the window width to avoid a re-layout flash, then track the
	// container (it can be narrower than the window).
	let columns = $state(boardColumns(window.innerWidth));
	let container: HTMLElement;

	$effect(() => {
		const observer = new ResizeObserver(([entry]) => {
			columns = boardColumns(entry.contentRect.width);
		});
		observer.observe(container);
		return () => observer.disconnect();
	});
</script>

<div class="board" bind:this={container} style:--cols={columns} data-columns={columns}>
	{#each board.sections as section (section.id)}
		<Section {section} span={Math.min(section.span, columns)} />
	{/each}
</div>

<style>
	.board {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		gap: 1.5rem;
		align-items: start;
	}
</style>
