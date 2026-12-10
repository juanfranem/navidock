<script lang="ts">
	import { getStatus } from '#lib/api/status.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { boardTtls, integrationIds, pollInterval, pollValues } from '#lib/integrations/poll.js';
	import { valuesState } from '#lib/integrations/values.svelte.js';
	import { boardColumns } from '#lib/config/layout.js';
	import { startPolling } from '#lib/status/poller.js';
	import { statusState } from '#lib/status/state.svelte.js';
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

	// Cards before each section: the index of its first card, for the staggered entrance.
	const before = $derived(
		board.sections.map((_, i) => board.sections.slice(0, i).reduce((n, s) => n + s.cards.length, 0))
	);

	// Cards that asked for a status check; their ids (never URLs) go to the server.
	const checked = $derived(
		board.sections
			.flatMap((s) => s.cards)
			.filter((c) => c.type === 'link' && (c.options as { status?: boolean }).status)
			.map((c) => c.id)
	);

	$effect(() => {
		const ids = checked;
		if (ids.length === 0) return;
		return startPolling(() =>
			getStatus(ids).then((results) => {
				if (results) statusState.results = { ...statusState.results, ...results };
			})
		);
	});

	// Integration cards of this board: one request for all of them, ids only (ADR 0016).
	// Cards of plugins that are not installed too: the server says why (ADR 0021).
	// A string, so the poll restarts only when the set of ids really changes.
	const integrationKey = $derived(
		integrationIds(board, (type) => catalogState.polls(type)).join(',')
	);

	// Faster while a live card is on the board (ADR 0026); a number, so the
	// poll restarts only when the interval really changes.
	const interval = $derived(
		pollInterval(boardTtls(board, (type) => catalogState.lookup(type)?.spec.ttlSec))
	);

	$effect(() => {
		if (integrationKey === '') return;
		return pollValues(integrationKey.split(','), valuesState, { interval });
	});
</script>

<div class="board" bind:this={container} style:--cols={columns} data-columns={columns}>
	{#each board.sections as section, i (section.id)}
		<Section {section} span={Math.min(section.span, columns)} first={before[i]} />
	{/each}
</div>

<style>
	.board {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		gap: var(--gap-lg);
		align-items: start;
	}
</style>
