<script lang="ts">
	import { editMode } from '#lib/config/mode.svelte.js';
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t } from '#lib/i18n/index.js';

	/**
	 * A card's `connection` field (ADR 0023): one of the draft's connections of
	 * `integration` (the card's own, or the one the field names, ADR 0060).
	 * With exactly one and nothing chosen, a required field chooses that one;
	 * an optional field offers "Not used" and is never chosen for the user.
	 * "Manage connections" opens the settings page's Connections panel in a
	 * dialog on top, so the card form and what was typed in it stay.
	 */
	let {
		label,
		integration,
		required,
		value = $bindable(),
		invalid,
		describedBy
	}: {
		label: string;
		/** The id of the integration whose connections are listed. */
		integration: string;
		required: boolean;
		value: unknown;
		invalid: boolean;
		describedBy: string;
	} = $props();

	const editor = $derived(editMode.editor);
	let managing = $state(false);
	const choices = $derived(
		(editor?.draft.connections ?? []).filter((c) => c.integration === integration)
	);

	$effect(() => {
		if (required && (value === undefined || value === '') && choices.length === 1)
			value = choices[0].id;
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
			{#if !required}
				<option value="">{$t('connections.notUsed')}</option>
			{:else if choices.length !== 1 || !choices.some((c) => c.id === value)}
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
	<FormDialog
		title={$t('connections.title')}
		readonly
		onapply={() => true}
		onclose={() => (managing = false)}
	>
		{#await import('#lib/settings/ConnectionsPanel.svelte') then { default: ConnectionsPanel }}
			<ConnectionsPanel {editor} />
		{/await}
	</FormDialog>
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
