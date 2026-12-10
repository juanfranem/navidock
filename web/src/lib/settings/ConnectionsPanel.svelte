<script lang="ts">
	import { tick, untrack } from 'svelte';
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
		orphanConnections,
		serviceGroups,
		serviceStatus,
		type ServiceEntry
	} from '#lib/integrations/serviceGroups.js';
	import { integrationText } from '#lib/integrations/text.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import ServiceDetail, { type DetailRow } from './ServiceDetail.svelte';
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
	let query = $state('');
	const groups = $derived(serviceGroups(manifests, connections, query, serviceName));
	const orphans = $derived(orphanConnections(manifests, connections, query));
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
	/** The service whose detail is open. */
	let detail = $state<string | null>(null);
	let form = $state<{ id: string; integration: string; value?: Connection } | null>(null);
	/** The tile that opened the detail or the form: focus goes back to it when they close. */
	let opener: HTMLElement | null = null;
	let openerService = '';
	let allServices: HTMLElement | undefined = $state();
	/** Set when an add was refused at the limit. */
	let limitHit = $state(false);
	const full = $derived(connections.length >= MAX_CONNECTIONS);
	async function refocus() {
		await tick();
		if (opener?.isConnected) opener.focus();
		else
			// The tile under "Your connections" goes with the last connection: use the one by category.
			allServices
				?.querySelector<HTMLElement>(`[data-service-id="${CSS.escape(openerService)}"]`)
				?.focus();
	}
	function openService(s: ServiceEntry, tile: HTMLElement) {
		opener = tile;
		openerService = s.manifest.id;
		limitHit = false;
		if (s.connections.length > 0) detail = s.manifest.id;
		else add(s.manifest.id);
	}
	const detailManifest = $derived(detail ? manifestOf(detail) : undefined);
	const detailRows = $derived<DetailRow[]>(
		connections
			.filter((c) => c.integration === detail)
			.map((c) => {
				const spec = detailManifest?.connection;
				const state = stateOf(c);
				return {
					id: c.id,
					name: c.name,
					address: spec ? connectionOrigin(spec, c.options) : '',
					state:
						state && spec
							? { key: STATE_KEYS[state], warn: keyWarning(spec, state), code: state }
							: undefined
				};
			})
	);
	// Deleting the last connection leaves nothing to show.
	$effect(() => {
		if (detail && detailRows.length === 0) detail = null;
	});

	// `?open=<id>` opens that connection (an unknown id opens nothing), then the
	// parameter goes, so a reload does not open it again.
	$effect(() => {
		const id = open;
		if (!id) return;
		const c = untrack(() => connections.find((x) => x.id === id && manifestOf(x.integration)));
		if (c) form = { id, integration: c.integration, value: c };
		void goto(resolve('/settings/[section]', { section: 'connections' }), {
			replaceState: true
		});
	});

	function add(integration: string) {
		if (full) {
			limitHit = true;
			return;
		}
		form = { id: newId(editor.draft), integration };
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
		void refocus();
	}
</script>

<h1>{$t('settings.connections')}</h1>

<label class="search">
	{$t('connections.search')}
	<input type="search" bind:value={query} autocomplete="off" />
</label>
<p class="hint" role="status">
	{limitHit && full
		? $t('connections.limit', { n: MAX_CONNECTIONS })
		: groups.length === 0 && orphans.length === 0 && query.trim()
			? $t('connections.noMatch')
			: ''}
</p>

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
					onclick={(e: MouseEvent) => openService(s, e.currentTarget as HTMLElement)}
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
{:else if connections.length === 0 && !query.trim()}
	<p class="hint">{$t('connections.empty')}</p>
{/if}

{#if orphans.length > 0}
	<section aria-labelledby="conn-orphans">
		<h2 id="conn-orphans">{$t('connections.orphans')}</h2>
		<ul class="orphans">
			{#each orphans as c (c.id)}
				<li data-testid="orphan-connection">
					<ServiceLogo manifest={{ id: c.integration, name: c.name }} />
					<div class="info">
						<strong title={c.name}>{c.name}</strong>
						<span class="meta" title={c.integration}>{c.integration}</span>
					</div>
				</li>
			{/each}
		</ul>
	</section>
{/if}

{#if groups.length > 0}
	<section aria-labelledby="conn-all" bind:this={allServices}>
		<h2 id="conn-all">{$t('connections.allServices')}</h2>
		{#each groups as g (g.category)}
			<h3>{$t(`edit.category.${g.category}` as MessageKey)}</h3>
			{@render tiles(g.services)}
		{/each}
	</section>
{/if}

{#if detail && detailManifest}
	<ServiceDetail
		title={integrationText(detailManifest, detailManifest.connection!.labelKey, $locale)}
		rows={detailRows}
		canAdd={connections.length < MAX_CONNECTIONS}
		onedit={(id: string) => {
			const c = connections.find((x) => x.id === id);
			if (!c) return;
			detail = null;
			form = { id, integration: c.integration, value: c };
		}}
		onadd={() => {
			const integration = detailManifest.id;
			detail = null;
			add(integration);
		}}
		onclose={() => (detail = null)}
	/>
{/if}

{#if form && manifestOf(form.integration)}
	{@const f = form}
	{@const value = f.value}
	<ConnectionForm
		manifest={manifestOf(f.integration)!}
		id={f.id}
		{value}
		{editor}
		savedConn={savedConn(f.id)}
		status={statusOf(f.id)}
		usedBy={usedBy(editor.draft, f.id, (type) => catalogState.lookup(type))}
		onapply={apply}
		onclose={() => {
			form = null;
			void refocus();
		}}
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
	.orphans {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.orphans li {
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
		min-width: 0;
		font-size: 0.875rem;
	}
	.info .meta {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.search {
		display: grid;
		gap: 0.25rem;
		max-width: 20rem;
		font-size: 0.875rem;
	}
	.search input {
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
	}
	@media (max-width: 40rem) {
		.grid {
			grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
		}
	}
</style>
