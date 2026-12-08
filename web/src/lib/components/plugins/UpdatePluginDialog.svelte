<script lang="ts">
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t } from '#lib/i18n/index.js';
	import {
		checkUpdates,
		previewPlugin,
		updatePlugin,
		type Candidate,
		type InstalledPlugin,
		type PluginError,
		type PluginList,
		type Preview
	} from '#lib/plugins/api.js';
	import type { Message } from '#lib/plugins/messages.js';
	import PluginErrorView from './PluginErrorView.svelte';
	import PluginPreview from './PluginPreview.svelte';

	/**
	 * "Check for updates" of one plugin (Q7 = A: only when asked): its newer
	 * versions; choosing one shows its preview with the hosts it adds marked
	 * and a warning when it sends the saved secret another way (#75), and
	 * Update sends that digest.
	 */
	let {
		plugin,
		name,
		onchanged,
		onclose
	}: {
		plugin: InstalledPlugin;
		name: string;
		onchanged: (list: PluginList, notice: Message) => void;
		onclose: () => void;
	} = $props();

	let versions = $state<Candidate[] | null>(null);
	let preview = $state<Preview | null>(null);
	let error = $state<PluginError | null>(null);
	let busy = $state(false);
	/** Counts review requests: only the answer to the latest one is shown. */
	let reviews = 0;

	async function check() {
		const res = await checkUpdates(plugin.id);
		if (res.ok) versions = res.value.versions;
		else error = res.error;
	}
	void check();

	async function review(version: string) {
		error = null;
		preview = null;
		busy = true;
		const mine = ++reviews;
		const res = await previewPlugin(plugin.source, version);
		if (mine !== reviews) return;
		busy = false;
		if (res.ok) preview = res.value;
		else error = res.error;
	}

	async function apply(): Promise<boolean> {
		if (!preview) return false;
		error = null;
		const { version, sha256 } = preview.plugin;
		const res = await updatePlugin(plugin.id, version, sha256);
		if (!res.ok) {
			error = res.error;
			if (res.error.kind === 'api' && res.error.code === 'digest_changed') preview = null;
			return false;
		}
		onchanged(res.value, { key: 'plugins.updated', params: { name, version } });
		return true;
	}
</script>

<FormDialog
	title={$t('plugins.updateTitle', { name })}
	onapply={apply}
	{onclose}
	readonly={!preview}
	applyLabel={$t('plugins.update')}
>
	<p class="hint" role="status">
		{#if versions === null && !error}
			{$t('plugins.checking')}
		{:else if busy}
			{$t('plugins.reviewing')}
		{:else if versions?.length === 0}
			{$t('plugins.upToDate', { name, version: plugin.version })}
		{/if}
	</p>
	{#if versions?.length}
		<h3>{$t('plugins.newer')}</h3>
		<ul class="versions" data-testid="plugin-newer">
			{#each versions as v (v.version)}
				<li>
					<button
						type="button"
						aria-pressed={preview?.plugin.version === v.version}
						onclick={() => review(v.version)}
					>
						{$t('plugins.reviewVersion', { version: v.version })}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
	{#if error}<PluginErrorView {error} />{/if}
	{#if preview}<!-- A broken plugin's hosts and secret are unknown: mark nothing as new. -->
		<PluginPreview
			{preview}
			installedHosts={plugin.error ? undefined : plugin.hosts}
			installedSecret={plugin.error ? undefined : plugin.secret}
		/>{/if}
</FormDialog>

<style>
	h3 {
		margin: 0 0 0.25rem;
		font-size: 0.875rem;
	}
	.versions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.375rem;
		margin: 0 0 0.75rem;
		padding: 0;
		list-style: none;
	}
	.versions button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: 0.5rem;
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		font-size: 0.875rem;
		cursor: pointer;
	}
	.versions button[aria-pressed='true'] {
		border-color: var(--accent);
	}
	p.hint {
		margin: 0 0 0.5rem;
	}
</style>
