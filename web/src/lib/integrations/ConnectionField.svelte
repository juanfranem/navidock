<script lang="ts">
	import type { Manifest } from '#lib/api/integrations.js';
	import { editMode } from '#lib/config/mode.svelte.js';
	import { t } from '#lib/i18n/index.js';

	/**
	 * A card's `connection` field (ADR 0023): one of the draft's connections of
	 * the card's integration. With exactly one and nothing chosen, that one is
	 * chosen. "Manage connections" opens the Connections dialog on top.
	 */
	let {
		label,
		manifest,
		value = $bindable(),
		invalid,
		describedBy
	}: {
		label: string;
		manifest: Manifest;
		value: unknown;
		invalid: boolean;
		describedBy: string;
	} = $props();

	const editor = $derived(editMode.editor);
	const choices = $derived(
		(editor?.draft.connections ?? []).filter((c) => c.integration === manifest.id)
	);
	let managing = $state(false);

	$effect(() => {
		if ((value === undefined || value === '') && choices.length === 1) value = choices[0].id;
	});
</script>

<div class="field">
	<label>
		{label}
		<select
			value={value ?? ''}
			onchange={(e) => (value = e.currentTarget.value || undefined)}
			aria-invalid={invalid}
			aria-describedby={describedBy}
		>
			{#if choices.length !== 1 || !choices.some((c) => c.id === value)}
				<option value="">{choices.length ? '' : $t('connections.none')}</option>
			{/if}
			{#each choices as c (c.id)}
				<option value={c.id}>{c.name}</option>
			{/each}
		</select>
	</label>
	{#if editor}
		<button type="button" onclick={() => (managing = true)}>{$t('connections.manage')}</button>
	{/if}
</div>

{#if managing && editor}
	{#await import('./ConnectionsDialog.svelte') then { default: ConnectionsDialog }}
		<ConnectionsDialog {editor} onclose={() => (managing = false)} />
	{/await}
{/if}

<style>
	.field {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		column-gap: 0.375rem;
	}
	.field label {
		flex: 1 1 12rem;
		min-width: 0;
	}
	select {
		width: 100%;
		min-width: 0;
	}
	button {
		margin-bottom: 0.75rem;
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		white-space: nowrap;
		cursor: pointer;
	}
</style>
