<script lang="ts">
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { locale, t } from '#lib/i18n/index.js';
	import {
		installPlugin,
		previewPlugin,
		type PluginError,
		type PluginList,
		type Preview
	} from '#lib/plugins/api.js';
	import { pluginText, type Message } from '#lib/plugins/messages.js';
	import { parseSource } from '#lib/plugins/sources.js';
	import PluginErrorView from './PluginErrorView.svelte';
	import PluginPreview from './PluginPreview.svelte';

	/**
	 * "Add plugin": a repository URL, checked here like the server does, then
	 * the preview of its newest compatible version; Install sends the digest
	 * shown (Q4 = A).
	 */
	let {
		onchanged,
		onclose
	}: { onchanged: (list: PluginList, notice: Message) => void; onclose: () => void } = $props();

	let repo = $state('');
	let invalid = $state(false);
	let reviewing = $state(false);
	let preview = $state<Preview | null>(null);
	let error = $state<PluginError | null>(null);
	/** Counts previews and edits: an answer for an older source is dropped. */
	let edits = 0;

	function edited() {
		edits++;
		preview = null;
		reviewing = false;
	}

	async function apply(): Promise<boolean> {
		error = null;
		if (!preview) {
			const source = parseSource(repo.trim());
			invalid = source === null;
			if (!source) return false;
			reviewing = true;
			const mine = ++edits;
			const res = await previewPlugin(source);
			if (mine !== edits) return false;
			reviewing = false;
			if (res.ok) preview = res.value;
			else error = res.error;
			return false;
		}
		const p = preview;
		const res = await installPlugin(p.source, p.plugin.version, p.plugin.sha256);
		if (!res.ok) {
			error = res.error;
			// The release changed: the user reviews it again before installing.
			if (res.error.kind === 'api' && res.error.code === 'digest_changed') preview = null;
			return false;
		}
		const name = pluginText(p.plugin.i18n, p.plugin.nameKey, $locale, p.plugin.id);
		onchanged(res.value, { key: 'plugins.installed', params: { name, version: p.plugin.version } });
		return true;
	}
</script>

<FormDialog
	title={$t('plugins.add')}
	onapply={apply}
	{onclose}
	applyLabel={$t(preview ? 'plugins.install' : 'plugins.review')}
>
	<label>
		{$t('plugins.repo')}
		<input
			bind:value={repo}
			oninput={edited}
			autocapitalize="none"
			autocomplete="off"
			spellcheck="false"
			placeholder="https://github.com/owner/repo"
			aria-invalid={invalid ? 'true' : undefined}
			aria-describedby={invalid ? 'plugin-repo-error' : 'plugin-repo-hint'}
		/>
	</label>
	{#if invalid}
		<span class="error" id="plugin-repo-error">{$t('plugins.invalidRepo')}</span>
	{:else}
		<span class="hint" id="plugin-repo-hint">{$t('plugins.repoHint')}</span>
	{/if}
	<p class="hint" role="status">{reviewing ? $t('plugins.reviewing') : ''}</p>
	{#if error}<PluginErrorView {error} />{/if}
	{#if preview}<PluginPreview {preview} />{/if}
</FormDialog>

<style>
	.hint {
		display: block;
		margin: -0.5rem 0 0.75rem;
	}
	p.hint {
		margin: 0;
	}
</style>
