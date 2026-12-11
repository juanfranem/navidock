<script lang="ts">
	import { tick } from 'svelte';
	import { locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import {
		listPlugins,
		removePlugin,
		rollbackPlugin,
		type InstalledPlugin,
		type PluginError,
		type PluginList
	} from '#lib/plugins/api.js';
	import {
		pluginErrorMessage,
		pluginText,
		problemMessage,
		type Message
	} from '#lib/plugins/messages.js';
	import { toasts } from '#lib/toast/toasts.svelte.js';
	import { sourceURL } from '#lib/plugins/sources.js';
	import AddPluginDialog from '#lib/components/plugins/AddPluginDialog.svelte';
	import PluginErrorView from '#lib/components/plugins/PluginErrorView.svelte';
	import UpdatePluginDialog from '#lib/components/plugins/UpdatePluginDialog.svelte';

	/**
	 * "Plugins" (M8e; a settings section since M22f): the installed plugins, and
	 * adding, updating, rolling back and removing them. Changes go to the server
	 * at once (the page's Save button does not apply), then the integration
	 * catalog reloads so card types appear or go without a page reload. Loaded
	 * with import() only when opened.
	 */

	let list = $state<PluginList | null>(null);
	let error = $state<PluginError | null>(null);
	let notice = $state<Message | null>(null);
	let form = $state<{ kind: 'add' } | { kind: 'update'; plugin: InstalledPlugin } | null>(null);
	let addButton = $state<HTMLButtonElement>();
	/**
	 * A rollback or removal is running: the plugin buttons do nothing until it
	 * ends (a second rollback would swap back). aria-disabled rather than
	 * disabled, so the pressed button keeps focus.
	 */
	let pending = $state(false);

	async function load() {
		const res = await listPlugins();
		if (res.ok) list = res.value;
		else fail(res.error);
	}
	void load();

	const nameOf = (p: InstalledPlugin) => pluginText(list?.i18n[p.id], p.nameKey, $locale, p.id);
	const repoOf = (source: string) => source.replace(/^github\.com\//, '');

	/** The error stays under the list and is also said in a toast. */
	function fail(e: PluginError) {
		error = e;
		const m = pluginErrorMessage(e, $locale);
		toasts.push({ kind: 'error', text: $t(m.key, m.params) });
	}

	async function changed(next: PluginList | null, message: Message) {
		error = null;
		notice = message;
		toasts.push({ kind: 'ok', text: $t(message.key, message.params) });
		if (next) list = next;
		else await load();
		await catalogState.load();
	}

	async function rollback(p: InstalledPlugin) {
		if (pending) return;
		pending = true;
		notice = error = null;
		try {
			const res = await rollbackPlugin(p.id);
			if (!res.ok) {
				fail(res.error);
				return;
			}
			// The version the server says is current now, not what the list showed.
			const version = res.value.plugins.find((x) => x.id === p.id)?.version ?? '';
			await changed(res.value, {
				key: 'plugins.rolledBack',
				params: { name: nameOf(p), version }
			});
		} finally {
			pending = false;
		}
	}

	async function remove(p: InstalledPlugin) {
		if (pending) return;
		const name = nameOf(p);
		if (!confirm($t('plugins.removeConfirm', { name }))) return;
		pending = true;
		notice = error = null;
		try {
			const res = await removePlugin(p.id);
			if (!res.ok) {
				fail(res.error);
				return;
			}
			await changed(null, { key: 'plugins.removed', params: { name } });
		} finally {
			pending = false;
		}
		// The pressed button is gone: keep focus on the page's Add button.
		await tick();
		addButton?.focus();
	}
</script>

<h1>{$t('settings.plugins')}</h1>
<p class="hint" data-testid="saved-at-once">{$t('settings.savedAtOnce')}</p>

<div class="panel">
	{#if list}
		{#if list.plugins.length === 0}
			<p class="hint" data-testid="plugins-empty">{$t('plugins.empty')}</p>
		{:else}
			<ul class="plugins" aria-label={$t('plugins.installedList')} data-testid="plugins-list">
				{#each list.plugins as p (p.id)}
					{@const name = nameOf(p)}
					{@const href = sourceURL(p.source)}
					<li data-testid="plugin" data-id={p.id}>
						<div class="title">
							<strong>{name}</strong>
							<span class="muted">{p.id} · {$t('plugins.version', { version: p.version })}</span>
						</div>
						<div class="muted">
							{#if href}
								<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- the plugin's GitHub page, not an app route -->
								<a {href} target="_blank" rel="noopener noreferrer">{repoOf(p.source)}</a>
							{:else}{p.source}{/if}
						</div>
						{#if p.error}
							{@const m = problemMessage(p.error)}
							<p class="broken" data-testid="plugin-broken">
								{$t('plugins.broken', { reason: $t(m.key, m.params) })}
							</p>
						{/if}
						<div class="actions">
							<button
								type="button"
								aria-label={$t('plugins.checkUpdatesFor', { name })}
								aria-disabled={pending}
								onclick={() => {
									if (!pending) form = { kind: 'update', plugin: p };
								}}
							>
								{$t('plugins.checkUpdates')}
							</button>
							{#if p.previousVersion}
								<button
									type="button"
									aria-label={$t('plugins.rollbackFor', { name, version: p.previousVersion })}
									aria-disabled={pending}
									onclick={() => rollback(p)}
								>
									{$t('plugins.rollback', { version: p.previousVersion })}
								</button>
							{/if}
							<button
								type="button"
								class="danger"
								aria-label={$t('plugins.removeFor', { name })}
								aria-disabled={pending}
								onclick={() => remove(p)}
							>
								{$t('plugins.remove')}
							</button>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
		<button
			type="button"
			class="add"
			bind:this={addButton}
			onclick={() => {
				notice = error = null;
				form = { kind: 'add' };
			}}
		>
			+ {$t('plugins.add')}
		</button>
	{:else if !error}
		<p class="hint" role="status">{$t('plugins.loading')}</p>
	{/if}
	<p role="status" class="hint notice" data-testid="plugins-notice">
		{#if notice}{$t(notice.key, notice.params)}{/if}
	</p>
	{#if error}<PluginErrorView {error} />{/if}
</div>

{#if form?.kind === 'add'}
	<AddPluginDialog onchanged={changed} onclose={() => (form = null)} />
{:else if form?.kind === 'update'}
	{@const p = form.plugin}
	<UpdatePluginDialog
		plugin={p}
		name={nameOf(p)}
		onchanged={changed}
		onclose={() => (form = null)}
	/>
{/if}

<style>
	h1 {
		margin: 0 0 0.5rem;
		font-size: 1.25rem;
	}
	.hint {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.plugins {
		margin: 0 0 0.75rem;
		padding: 0;
		list-style: none;
	}
	.plugins li {
		padding: 0.5rem 0;
		border-bottom: 1px solid var(--border);
		overflow-wrap: anywhere;
	}
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.5rem;
	}
	.muted {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.broken {
		margin: 0.25rem 0 0;
		color: var(--danger);
		font-size: 0.8125rem;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.375rem;
		margin-top: 0.375rem;
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		font-size: 0.875rem;
		cursor: pointer;
	}
	button[aria-disabled='true'] {
		opacity: 0.6;
		cursor: progress;
	}
	.danger {
		border-color: var(--danger);
		color: var(--danger);
	}
	.notice {
		margin: 0.5rem 0;
	}
</style>
