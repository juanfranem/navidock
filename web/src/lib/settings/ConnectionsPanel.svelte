<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { getSecretStatus, type SecretStatus } from '#lib/api/connections.js';
	import { newId } from '#lib/config/ids.js';
	import { configState } from '#lib/config/state.svelte.js';
	import type { Manifest } from '#lib/api/integrations.js';
	import type { Connection } from '#lib/config/types.js';
	import type { Editor, SecretChange } from '#lib/edit/editor.svelte.js';
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import ConnectionForm from '#lib/integrations/ConnectionForm.svelte';
	import {
		connectionOrigin,
		keyState,
		keyWarning,
		MAX_CONNECTIONS,
		usedBy,
		type KeyState
	} from '#lib/integrations/connections.js';
	import {
		serviceGroups,
		serviceStatus,
		type ServiceEntry
	} from '#lib/integrations/serviceGroups.js';
	import { integrationText } from '#lib/integrations/text.js';
	import ServiceTile from './ServiceTile.svelte';

	/**
	 * The dashboard's connections (M4d3; a settings section since M22f): a list,
	 * and a form per connection on top of it. Changes go to the editor's draft
	 * like any other edit, and the keys travel on Save. `?open=<id>` opens that
	 * connection's form at once; only an id of the draft counts.
	 */
	let { editor }: { editor: Editor } = $props();
	const open = $derived(page.url.searchParams.get('open'));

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

	const serviceName = (m: Manifest) =>
		m.connection ? integrationText(m, m.connection.labelKey, $locale) : m.id;
	const groups = $derived(serviceGroups(manifests, connections, '', serviceName));
	const connected = $derived(
		groups.flatMap((g) => g.services).filter((s) => s.connections.length > 0)
	);
	function statusOfService(s: ServiceEntry) {
		const states = s.connections.map(stateOf).filter((x): x is KeyState => x !== null);
		// A service whose connections need no key is connected as soon as it has one.
		return s.connections.length > 0 && states.length === 0
			? 'connected'
			: serviceStatus(s.manifest.connection!, states);
	}
	// Until the service detail (AC4/AC5) a tile opens its first connection, or a new one.
	function openService(s: ServiceEntry) {
		if (s.connections.length > 0) form = { id: s.connections[0].id, value: s.connections[0] };
		else add();
	}

	let form = $state<{ id: string; value?: Connection } | null>(null);

	// `?open=<id>` opens that connection (an unknown id opens nothing), then the
	// parameter goes, so a reload does not open it again.
	$effect(() => {
		const id = open;
		if (!id) return;
		const c = untrack(() => connections.find((x) => x.id === id && manifestOf(x.integration)));
		if (c) form = { id, value: c };
		void goto(resolve('/settings/[section]', { section: 'connections' }), {
			replaceState: true
		});
	});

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

<h1>{$t('settings.connections')}</h1>

{#snippet tiles(list: ServiceEntry[])}
	<ul class="grid">
		{#each list as s (s.manifest.id)}
			<li>
				<ServiceTile
					id={s.manifest.id}
					category={s.manifest.category}
					name={serviceName(s.manifest)}
					count={s.connections.length}
					status={statusOfService(s)}
					onclick={() => openService(s)}
				/>
			</li>
		{/each}
	</ul>
{/snippet}

{#if connected.length > 0}
	<section aria-labelledby="conn-yours">
		<h2 id="conn-yours">{$t('connections.yours')}</h2>
		{@render tiles(connected)}
	</section>
{/if}

<section aria-labelledby="conn-all">
	<h2 id="conn-all">{$t('connections.allServices')}</h2>
	{#each groups as g (g.category)}
		<h3>{$t(`edit.category.${g.category}` as MessageKey)}</h3>
		{@render tiles(g.services)}
	{/each}
</section>

<div class="panel">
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
</div>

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
	h1 {
		margin: 0 0 1rem;
		font-size: 1.25rem;
	}
	.hint {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	h2 {
		margin: 1rem 0 0.5rem;
		font-size: 1rem;
	}
	h3 {
		margin: 0.75rem 0 0.375rem;
		color: var(--muted);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr));
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.grid li {
		padding: 0;
		border: 0;
		background: none;
	}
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
