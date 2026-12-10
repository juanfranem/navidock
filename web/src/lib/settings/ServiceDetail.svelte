<script lang="ts" module>
	import type { MessageKey } from '#lib/i18n/index.js';

	export type DetailRow = {
		id: string;
		name: string;
		address: string;
		/** The key state as text, if the service has a key. */
		state?: { key: MessageKey; warn: boolean; code: string };
	};
</script>

<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';

	/** One connected service (M22g): its connections with Edit, and Add another. */
	let {
		title,
		rows,
		canAdd,
		onedit,
		onadd,
		onclose
	}: {
		title: string;
		rows: DetailRow[];
		canAdd: boolean;
		onedit: (id: string) => void;
		onadd: () => void;
		onclose: () => void;
	} = $props();
</script>

<FormDialog {title} onapply={() => true} {onclose} readonly>
	<ul class="list">
		{#each rows as r (r.id)}
			<li data-testid="connection">
				<div class="info">
					<strong title={r.name}>{r.name}</strong>
					{#if r.address}<span class="meta" title={r.address}>{r.address}</span>{/if}
					{#if r.state}
						<span class="state" class:warn={r.state.warn} data-state={r.state.code}>
							{$t(r.state.key)}
						</span>
					{/if}
				</div>
				<button
					type="button"
					aria-label={$t('connections.editNamed', { name: r.name })}
					onclick={() => onedit(r.id)}
				>
					{$t('connections.edit')}
				</button>
			</li>
		{/each}
	</ul>
	<button type="button" class="add" onclick={onadd} disabled={!canAdd}>
		+ {$t('connections.addAnother')}
	</button>
</FormDialog>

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
</style>
