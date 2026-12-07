<script lang="ts">
	import { resolve } from '$app/paths';
	import { editMode } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { t } from '#lib/i18n/index.js';
	import Board from './Board.svelte';

	/** undefined = the first board (route "/"). */
	let { slug }: { slug: string | undefined } = $props();

	const boards = $derived(configState.doc?.boards ?? []);
	const board = $derived(slug === undefined ? boards[0] : boards.find((b) => b.slug === slug));
</script>

{#if editMode.View}
	<editMode.View {slug} />
{:else if configState.status === 'loading' && !configState.doc}
	<p role="status">{$t('dashboard.loading')}</p>
{:else if configState.status === 'error' || configState.status === 'unauthenticated'}
	<div role="alert">
		<p>{$t('dashboard.loadError')}</p>
		<button type="button" onclick={() => configState.load()}>{$t('dashboard.retry')}</button>
	</div>
{:else if boards.length === 0}
	<p data-testid="empty">{$t('dashboard.empty')}</p>
{:else if !board}
	<p>{$t('board.notFound')}</p>
	<a href={resolve('/')}>{$t('error.backHome')}</a>
{:else}
	<h1 class="visually-hidden">{board.title}</h1>
	{#key board.id}
		<Board {board} />
	{/key}
{/if}

<style>
	a {
		color: var(--accent);
	}
	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
