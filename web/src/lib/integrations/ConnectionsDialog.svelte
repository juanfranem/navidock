<script lang="ts">
	import { getSecretStatus, type SecretStatus } from '#lib/api/connections.js';
	import { newId } from '#lib/config/ids.js';
	import { configState } from '#lib/config/state.svelte.js';
	import type { Connection } from '#lib/config/types.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import type { Editor, SecretChange } from '#lib/edit/editor.svelte.js';
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import { catalogState } from './catalog.svelte.js';
	import ConnectionForm from './ConnectionForm.svelte';
	import {
		connectionOrigin,
		keyState,
		keyWarning,
		MAX_CONNECTIONS,
		usedBy,
		type KeyState
	} from './connections.js';
	import { integrationText } from './text.js';

	/**
	 * The dashboard's connections (M4d3): a list, and a form per connection on
	 * top of it. Changes go to the editor's draft like any other edit.
	 * `open` names a connection whose form opens at once.
	 */
	let { editor, onclose, open }: { editor: Editor; onclose: () => void; open?: string } = $props();

	const manifests = $derived(catalogState.manifests.filter((m) => m.connection));
	const connections = $derived(editor.draft.connections ?? []);
	const manifestOf = (integration: string) => manifests.find((m) => m.id === integration);
	const savedConn = (id: string) => configState.doc?.connections?.find((c) => c.id === id);

	// Saved key states, read once: connections added here have none yet.
	let statuses = $state<Record<string, SecretStatus | null>>({});
	async function load(id: string) {
		const r = await getSecretStatus(id);
		statuses[id] = r.ok ? r.value : r.error.kind === 'unknown_connection' ? { set: false } : null;
	}
	// Only saved connections can have a key: ask the server about those.
	for (const c of configState.doc?.connections ?? []) void load(c.id);
	/** A connection's key status; one not saved yet has none. */
	const statusOf = (id: string) => (savedConn(id) ? statuses[id] : { set: false as const });

	const STATE_KEYS: Record<KeyState, MessageKey> = {
		pending: 'connections.state.pending',
		removing: 'connections.state.removing',
		saved: 'connections.state.saved',
		other: 'connections.state.other',
		none: 'connections.state.none',
		loading: 'connections.state.loading',
		unknown: 'connections.state.unknown'
	};
	function stateOf(c: Connection): KeyState | null {
		const spec = manifestOf(c.integration)?.connection;
		if (!spec?.secret) return null;
		return keyState(spec, c, savedConn(c.id), editor.pendingSecret(c.id), statusOf(c.id));
	}

	// svelte-ignore state_referenced_locally
	let form = $state<{ id: string; value?: Connection } | null>(
		open && connections.some((c) => c.id === open && manifestOf(c.integration))
			? { id: open, value: connections.find((c) => c.id === open) }
			: null
	);

	function add() {
		form = { id: newId(editor.draft) };
	}

	function apply(c: Connection, secret: SecretChange | null | undefined) {
		editor.apply((d) => {
			const list = d.connections ?? [];
			const i = list.findIndex((x) => x.id === c.id);
			if (i >= 0) list[i] = c;
			else list.push(c);
			d.connections = list;
		});
		if (secret !== undefined) editor.setSecret(c.id, secret);
	}

	function remove(id: string, name: string) {
		if (!confirm($t('connections.deleteConfirm', { name }))) return;
		editor.apply((d) => {
			d.connections = (d.connections ?? []).filter((c) => c.id !== id);
			if (d.connections.length === 0) delete d.connections;
		});
		editor.setSecret(id, null);
		form = null;
	}
</script>

<FormDialog title={$t('connections.title')} readonly onapply={() => true} {onclose}>
	{#if connections.length === 0}
		<p class="hint">{$t('connections.empty')}</p>
	{:else}
		<ul class="list">
			{#each connections as c (c.id)}
				{@const m = manifestOf(c.integration)}
				{@const origin = m?.connection ? connectionOrigin(m.connection, c.options) : ''}
				{@const state = stateOf(c)}
				<li data-testid="connection">
					<ServiceLogo manifest={{ id: c.integration, category: m?.category, name: c.name }} />
					<div class="info">
						<strong title={c.name}>{c.name}</strong>
						<span class="meta" title={origin}>
							{m?.connection
								? integrationText(m, m.connection.labelKey, $locale)
								: c.integration}{origin ? ` · ${origin}` : ''}
						</span>
						{#if state}
							<span
								class="state"
								class:warn={!!m?.connection && keyWarning(m.connection, state)}
								data-state={state}
							>
								{$t(STATE_KEYS[state])}
							</span>
						{/if}
					</div>
					{#if m}
						<button
							type="button"
							aria-label={$t('connections.editNamed', { name: c.name })}
							onclick={() => (form = { id: c.id, value: c })}
						>
							{$t('connections.edit')}
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	<button
		type="button"
		class="add"
		onclick={add}
		disabled={manifests.length === 0 || connections.length >= MAX_CONNECTIONS}
	>
		+ {$t('connections.add')}
	</button>
</FormDialog>

{#if form}
	{@const f = form}
	{@const value = f.value}
	<ConnectionForm
		{manifests}
		id={f.id}
		{value}
		{editor}
		savedConn={savedConn(f.id)}
		status={statusOf(f.id)}
		usedBy={usedBy(editor.draft, f.id, (type) => catalogState.lookup(type))}
		onapply={apply}
		onclose={() => (form = null)}
		ondelete={value ? () => remove(f.id, value.name) : undefined}
	/>
{/if}

<style>
	.list {
		display: grid;
		gap: 0.5rem;
		margin: 0 0 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.5rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
	}
	.info {
		display: grid;
		flex: 1;
		min-width: 0;
		gap: 0.125rem;
		font-size: 0.875rem;
	}
	.info > strong,
	.meta {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.meta,
	.state {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.state.warn {
		color: var(--danger);
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.add {
		margin-bottom: 1rem;
	}
</style>
