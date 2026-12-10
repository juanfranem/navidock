<script lang="ts">
	import { beforeNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { openConnection } from '#lib/settings/links.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { editMode, startEditing, stopEditing } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import SaveBar from '#lib/edit/SaveBar.svelte';
	import SaveMessages from '#lib/edit/SaveMessages.svelte';
	import { t } from '#lib/i18n/index.js';
	import { sectionFrom, visibleSections } from '#lib/settings/sections.js';
	import SettingsShell from '#lib/settings/SettingsShell.svelte';

	const hasConnections = $derived(catalogState.manifests.some((m) => m.connection));
	const sections = $derived(
		visibleSections(sessionState.current, configState.redacted, hasConnections)
	);
	// A section the visitor does not have (Plugins signed out, Connections with
	// no integration that has one) shows General.
	const current = $derived(sectionFrom(page.params.section, sections));
	// The menu knows Connections only once the catalog is there.
	const waiting = $derived(page.params.section === 'connections' && !catalogState.loaded);
	// The last editor stays on screen while a new one opens (after an import or a
	// save), so the panels and their notices are not torn down in between.
	let shown = $state.raw<NonNullable<typeof editMode.editor> | undefined>();
	$effect(() => {
		if (editMode.editor) shown = editMode.editor;
		else if (known && !allowed) shown = undefined;
	});
	const editor = $derived(shown);

	// Who may open the settings is who may edit (ADR 0088). Wait for the
	// session and the config: until then nothing is known.
	const known = $derived(sessionState.loaded && configState.status === 'ready');
	const allowed = $derived(known && sections.length > 0);

	// Set once the user is on the way out, so the editor is not started again
	// in the moment between closing it and the page going away.
	let leaving = false;

	$effect(() => {
		// A visitor who may not edit (the guest view) has no settings.
		if (known && !allowed && !leaving) void goto(resolve('/'), { replaceState: true });
	});

	// Opening a section starts the editor, unless one is open already (a draft
	// from the board editor is kept); after a save a fresh one is opened.
	$effect(() => {
		if (!allowed || leaving || editMode.editor || editMode.loading || editMode.failed) return;
		// The page is about to reload for a changed "load icons" setting.
		if (configState.needsReload) return;
		void startEditing();
	});

	beforeNavigate(({ to, willUnload }) => {
		if (willUnload || !to || to.url.pathname.startsWith(resolve('/settings'))) return;
		leaving = true;
		// Leaving a clean draft leaves edit mode; unsaved changes stay for the board.
		if (!editMode.editor?.dirty) stopEditing();
	});

	$effect(() => {
		const guard = (e: BeforeUnloadEvent) => {
			if (editMode.editor?.dirty) e.preventDefault();
		};
		addEventListener('beforeunload', guard);
		return () => removeEventListener('beforeunload', guard);
	});

	function leave() {
		leaving = true;
		stopEditing();
		void goto(resolve('/'));
	}
</script>

{#if editor}
	<div class="bar">
		<strong>{$t('menu.settings')}</strong>
		<span class="spacer"></span>
		<SaveBar {editor} onsaved={stopEditing} onleave={leave} />
	</div>
	<SaveMessages {editor} onconnection={(id: string) => openConnection(id)} />
	<SettingsShell {sections} {current}>
		{#if waiting}
			<p role="status">{$t('dashboard.loading')}</p>
		{:else if current === 'appearance'}
			{#await import('#lib/settings/AppearancePanel.svelte') then { default: Panel }}
				<Panel {editor} />
			{/await}
		{:else if current === 'css'}
			{#await import('#lib/settings/CssPanel.svelte') then { default: Panel }}
				<Panel {editor} />
			{/await}
		{:else if current === 'users'}
			{#await import('#lib/settings/LoginPanel.svelte') then { default: Panel }}
				<Panel />
			{/await}
		{:else if current === 'connections'}
			{#await import('#lib/settings/ConnectionsPanel.svelte') then { default: Panel }}
				<Panel {editor} />
			{/await}
		{:else if current === 'plugins'}
			{#await import('#lib/settings/PluginsPanel.svelte') then { default: Panel }}
				<Panel />
			{/await}
		{:else}
			{#await import('#lib/settings/GeneralPanel.svelte') then { default: Panel }}
				<Panel {editor} onimported={stopEditing} />
			{/await}
		{/if}
	</SettingsShell>
{:else if editMode.failed}
	<p role="alert">{$t('edit.loadFailed')}</p>
{:else}
	<p role="status">{$t('dashboard.loading')}</p>
{/if}

<style>
	.bar {
		position: sticky;
		top: 0;
		z-index: 10;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin: -1rem -1rem 1rem;
		padding: 0.5rem 1rem;
		border-bottom: 1px solid var(--border);
		background: var(--bg);
	}
	.spacer {
		flex: 1;
	}
</style>
