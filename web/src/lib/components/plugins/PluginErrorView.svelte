<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import type { PluginError } from '#lib/plugins/api.js';
	import { pluginErrorMessage, problemMessage } from '#lib/plugins/messages.js';

	/** A failed plugin call: its message, then package problems or refused versions. */
	let { error }: { error: PluginError } = $props();

	const message = $derived(pluginErrorMessage(error, $locale));
	const problems = $derived(error.kind === 'api' ? error.problems : []);
	const versions = $derived(error.kind === 'api' ? error.versions.filter((v) => v.error) : []);
</script>

<div class="error" role="alert" data-testid="plugin-error">
	<p>{$t(message.key, message.params)}</p>
	{#if problems.length}
		<p>{$t('plugins.problems')}</p>
		<ul data-testid="plugin-problems">
			{#each problems as pr, i (i)}
				{@const m = problemMessage(pr.code)}
				<li>
					{#if pr.path}<code>{pr.path}</code>:{/if}
					{$t(m.key, m.params)}
				</li>
			{/each}
		</ul>
	{/if}
	{#if versions.length}
		<ul data-testid="plugin-refused">
			{#each versions as v (v.version)}
				{@const m = problemMessage(v.error ?? '')}
				<li>{$t('plugins.versionRefused', { version: v.version, reason: $t(m.key, m.params) })}</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.error {
		margin: 0 0 0.75rem;
		overflow-wrap: anywhere;
	}
	p {
		margin: 0 0 0.25rem;
	}
	ul {
		margin: 0;
		padding-left: 1.1rem;
	}
</style>
