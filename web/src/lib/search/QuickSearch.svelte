<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { configState } from '#lib/config/state.svelte.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t } from '#lib/i18n/index.js';
	import './messages.js';
	import { searchIndex, searchRank, type SearchEntry } from './search.js';

	let { onclose }: { onclose: () => void } = $props();

	const id = `qs-${Math.random().toString(36).slice(2)}`;
	let query = $state('');
	let active = $state(0);

	// Built from the document the page already has: a guest sees only the guest copy.
	const index = $derived(
		searchIndex(configState.doc ?? undefined, (kind) => $t(`search.kind.${kind}`))
	);
	const results = $derived(searchRank(index, query));
	// The results can shrink under the highlight (the document changes while open).
	const current = $derived(Math.max(0, Math.min(active, results.length - 1)));
	const count = $derived(
		results.length === 0
			? $t('search.none')
			: $t(results.length === 1 ? 'search.countOne' : 'search.countMany', { n: results.length })
	);

	function choose(e: SearchEntry | undefined) {
		if (!e) return;
		onclose();
		if (e.kind === 'board') {
			void goto(resolve('/b/[slug]', { slug: e.target }));
			return;
		}
		// A real anchor, so the card's own target and rel apply as for a click on it.
		const a = document.createElement('a');
		a.href = e.target;
		if (e.newTab) {
			a.target = '_blank';
			a.rel = 'noopener noreferrer';
		}
		a.click();
	}

	function onkeydown(ev: KeyboardEvent) {
		if (ev.isComposing) return;
		if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
			ev.preventDefault();
			if (results.length === 0) return;
			const step = ev.key === 'ArrowDown' ? 1 : -1;
			active = (current + step + results.length) % results.length;
			document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: 'nearest' });
		} else if (ev.key === 'Enter') {
			ev.preventDefault();
			choose(results[current]);
		}
	}
</script>

<FormDialog title={$t('search.title')} readonly onapply={() => false} {onclose}>
	<input
		type="text"
		role="combobox"
		aria-label={$t('search.quickLabel')}
		aria-expanded={results.length > 0}
		aria-controls="{id}-list"
		aria-autocomplete="list"
		aria-activedescendant={results.length > 0 ? `${id}-${current}` : undefined}
		placeholder={$t('search.placeholder')}
		autocomplete="off"
		spellcheck="false"
		bind:value={query}
		oninput={() => (active = 0)}
		{onkeydown}
	/>
	<p class="count" role="status">{count}</p>
	<ul id="{id}-list" role="listbox" aria-label={$t('search.title')}>
		{#each results as r, i (i)}
			<!-- Keyboard use goes through the combobox; the click is for the mouse. -->
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<li
				id="{id}-{i}"
				role="option"
				aria-selected={i === current}
				class:active={i === current}
				onclick={() => choose(r)}
				onmousemove={() => (active = i)}
			>
				<span class="title">{r.title}</span>
				<span class="meta">
					{r.kindLabel}{r.kind === 'board' ? '' : ` · ${r.board}`}
				</span>
			</li>
		{/each}
	</ul>
</FormDialog>

<style>
	input {
		width: 100%;
		margin-bottom: 0.25rem;
	}
	.count {
		margin: 0 0 0.5rem;
		color: var(--muted);
		font-size: 0.8125rem;
	}
	ul {
		max-height: min(20rem, 50dvh);
		margin: 0 0 0.75rem;
		padding: 0;
		list-style: none;
		overflow-y: auto;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 0 0.75rem;
		padding: 0.375rem 0.5rem;
		border-radius: var(--radius-sm);
		cursor: pointer;
	}
	li.active {
		background: var(--card-surface-hover);
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.title {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.meta {
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
