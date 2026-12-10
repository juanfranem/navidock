<script lang="ts">
	import ImportExport from '#lib/components/ImportExport.svelte';
	import { setSetting } from '#lib/config/settings.js';
	import type { Editor } from '#lib/edit/editor.svelte.js';
	import { t } from '#lib/i18n/index.js';

	/** "Load icons from other sites" (M1e) and the config's export and import. */
	let { editor, onimported }: { editor: Editor; onimported: () => void } = $props();

	const loadRemoteIcons = $derived(editor.draft.settings?.blockRemoteIcons !== true);
</script>

<h1>{$t('settings.general')}</h1>

<label class="check">
	<input
		type="checkbox"
		checked={loadRemoteIcons}
		aria-describedby="remote-icons-hint"
		onchange={(e) =>
			editor.apply((d) => setSetting(d, 'blockRemoteIcons', !e.currentTarget.checked || undefined))}
	/>
	{$t('form.loadRemoteIcons')}
</label>
<p class="hint" id="remote-icons-hint">{$t('form.loadRemoteIconsHint')}</p>

{#if editor.dirty}
	<p class="hint" data-testid="backup-dirty">{$t('settings.backupDirty')}</p>
{/if}
<div class="backup">
	<ImportExport {onimported} disabled={editor.dirty} />
</div>

<style>
	h1 {
		margin: 0 0 1rem;
		font-size: 1.25rem;
	}
	.check {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.hint {
		margin: 0.25rem 0 1.5rem;
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
