<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import favicon from '#lib/assets/favicon.svg';
	import { fetchHealth, type Health } from '#lib/api/health.js';
	import BoardNav from '#lib/components/BoardNav.svelte';
	import ImportExport from '#lib/components/ImportExport.svelte';
	import { editMode, startEditing } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { detectLocale, locale, t } from '#lib/i18n/index.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	locale.set(detectLocale(navigator.languages));
	void configState.load();

	let health = $state<Health | undefined>();
	void fetchHealth().then((h) => (health = h));

	$effect(() => {
		document.documentElement.lang = $locale;
	});

	// While editing, the nav shows the draft (new and renamed boards).
	const boards = $derived(editMode.editor?.draft.boards ?? configState.doc?.boards ?? []);
	const activeSlug = $derived(
		page.params.slug ?? (page.route.id === '/' ? boards[0]?.slug : undefined)
	);
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>{$t('app.title')}</title>
</svelte:head>

<header>
	<a class="brand" href={resolve('/')}>{$t('app.title')}</a>
	<BoardNav {boards} {activeSlug} />
	{#if !editMode.editor}
		<button
			type="button"
			class="edit"
			onclick={startEditing}
			disabled={configState.status !== 'ready' || editMode.loading}
		>
			{$t('menu.edit')}
		</button>
		{#if editMode.failed}
			<p class="edit-error" role="alert">{$t('edit.loadFailed')}</p>
		{/if}
		<ImportExport />
	{/if}
</header>

<main>
	{@render children()}
</main>

<footer>
	<p role="status" data-testid="health">
		{#if health === undefined}
			{$t('health.checking')}
		{:else if health.ok}
			{$t('health.ok', { version: health.version })}
		{:else}
			{$t('health.error')}
		{/if}
	</p>
</footer>

<style>
	:global(:root) {
		color-scheme: light dark;
		--bg: #f6f7f9;
		--fg: #1b1f24;
		--muted: #6b7280;
		--border: #d6d9de;
		--card-bg: #ffffff;
		--card-bg-hover: #eef1f5;
		--icon-bg: #e6eaf0;
		--accent: #2f6fed;
		--accent-fg: #ffffff;
		--danger: #c62828;
		--ok: #2e7d32;
		--row-h: 4.5rem;
	}
	@media (prefers-color-scheme: dark) {
		:global(:root) {
			--bg: #121418;
			--fg: #e6e8eb;
			--muted: #9aa1ab;
			--border: #2c3138;
			--card-bg: #1c2026;
			--card-bg-hover: #262b33;
			--icon-bg: #2a3038;
		}
	}
	:global(*, *::before, *::after) {
		box-sizing: border-box;
	}
	:global(body) {
		margin: 0;
		background: var(--bg);
		color: var(--fg);
		font-family: system-ui, sans-serif;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.5rem;
		padding: 0.75rem 1rem;
		border-bottom: 1px solid var(--border);
	}
	.brand {
		color: inherit;
		font-weight: 700;
		text-decoration: none;
	}
	.edit {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--accent);
		border-radius: 0.5rem;
		background: var(--accent);
		color: var(--accent-fg);
		font: inherit;
		cursor: pointer;
	}
	.edit-error {
		margin: 0;
		color: var(--danger);
		font-size: 0.875rem;
	}
	.edit:disabled {
		opacity: 0.5;
		cursor: default;
	}
	header :global(nav) {
		flex: 1;
	}
	main {
		padding: 1rem;
	}
	footer {
		padding: 0 1rem 1rem;
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
