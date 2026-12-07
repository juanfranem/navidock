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
	import { applyTheme } from '#lib/theme/apply.js';
	import { themePreview } from '#lib/theme/preview.svelte.js';
	import '#lib/theme/theme.css';
	import '#lib/components/cards/card.css';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	locale.set(detectLocale(navigator.languages));
	void configState.load();

	let health = $state<Health | undefined>();
	void fetchHealth().then((h) => (health = h));

	$effect(() => {
		document.documentElement.lang = $locale;
	});

	// While editing, the theme follows the draft, or the theme dialog while it
	// is open (live preview, ADR 0009).
	$effect(() => {
		const doc = editMode.editor?.draft ?? configState.doc;
		applyTheme(document.documentElement, themePreview.theme ?? doc?.settings?.theme);
	});

	// Custom CSS (ADR 0011) is our own /api/custom.css, linked only for the
	// saved document (the CSP forbids inline styles, so unsaved CSS cannot be
	// previewed). `v` changes with every save so the browser refetches it.
	// "?safe" in the address turns it off until the page is reloaded without it.
	const safeMode = new URLSearchParams(location.search).has('safe');
	const customCssHref = $derived(
		!safeMode && configState.doc?.settings?.customCss
			? `/api/custom.css?v=${encodeURIComponent(configState.etag)}`
			: undefined
	);

	// A saved change to "load icons from other sites" needs the page's CSP to
	// change too, which only a reload gets (see configState.needsReload).
	$effect(() => {
		if (configState.needsReload && !editMode.editor) location.reload();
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
	{#if customCssHref}
		<link rel="stylesheet" href={customCssHref} />
	{/if}
</svelte:head>

{#if safeMode}
	<p class="safe" role="status">{$t('safe.notice')}</p>
{/if}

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
	:global(*, *::before, *::after) {
		box-sizing: border-box;
	}
	:global(body) {
		margin: 0;
		background: var(--bg);
		color: var(--fg);
		font-family: system-ui, sans-serif;
	}
	.safe {
		margin: 0;
		padding: 0.5rem 1rem;
		background: var(--accent);
		color: var(--accent-fg);
		font-size: 0.875rem;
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
