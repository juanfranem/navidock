<script lang="ts">
	import { t } from '#lib/i18n/index.js';

	/**
	 * A connection's key (ADR 0019 Q2 = A): typed once, never shown back. With
	 * a key saved (or waiting for Save) it reads "Saved · Replace · Remove".
	 * `mode` is what Apply will do: keep the key, replace it with `value`, or
	 * remove it.
	 */
	let {
		label,
		help,
		saved,
		pending = false,
		address = false,
		mode = $bindable(),
		value = $bindable(),
		error
	}: {
		label: string;
		help?: string;
		/** A key is saved or waiting to be saved. */
		saved: boolean;
		/** The key is not saved yet: it is sent when the dashboard is saved. */
		pending?: boolean;
		/**
		 * The secret is a whole address (ADR 0063): typed in a text box, so a
		 * pasted address can be checked by eye; it is gone from the screen once
		 * applied and never shown again.
		 */
		address?: boolean;
		mode: 'keep' | 'replace' | 'remove';
		value: string;
		/** A translated problem with the typed value. */
		error?: string;
	} = $props();

	const id = `sec-${Math.random().toString(36).slice(2)}`;
	const editing = $derived(mode === 'replace' || (!saved && mode !== 'remove'));
	let input = $state<HTMLInputElement>();

	function replace() {
		mode = 'replace';
		value = '';
		queueMicrotask(() => input?.focus());
	}
	function keep() {
		mode = 'keep';
		value = '';
	}
</script>

<div class="secret" data-testid="secret-field">
	{#if editing}
		<label>
			{label}
			<input
				bind:this={input}
				bind:value
				type={address ? 'text' : 'password'}
				autocomplete={address ? 'off' : 'new-password'}
				spellcheck="false"
				data-1p-ignore
				data-lpignore="true"
				data-bwignore
				data-form-type="other"
				aria-invalid={!!error}
				aria-describedby="{id}-err{help ? ` ${id}-help` : ''}"
			/>
		</label>
		{#if help}<p class="hint" id="{id}-help">{help}</p>{/if}
		{#if error}<span class="error" id="{id}-err">{error}</span>{/if}
		{#if saved}
			<button type="button" class="link" onclick={keep}>{$t('connections.secret.keep')}</button>
		{/if}
	{:else}
		<span class="label">{label}</span>
		<p class="state">
			{#if mode === 'remove'}
				<span>{$t('connections.secret.willRemove')}</span>
				<button type="button" class="link" onclick={keep}>{$t('connections.secret.undo')}</button>
			{:else}
				<span>{$t(pending ? 'connections.state.pending' : 'connections.secret.saved')}</span>
				<button type="button" class="link" onclick={replace}>
					{$t('connections.secret.replace')}
				</button>
				<button type="button" class="link" onclick={() => (mode = 'remove')}>
					{$t('connections.secret.remove')}
				</button>
			{/if}
		</p>
	{/if}
</div>

<style>
	.secret {
		margin-bottom: 0.75rem;
	}
	.label {
		font-size: 0.875rem;
	}
	.state {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin: 0.25rem 0 0;
		font-size: 0.875rem;
	}
	.state span:first-child::after {
		content: ' ·';
		color: var(--muted);
	}
	.hint {
		margin: -0.25rem 0 0.5rem;
	}
	.link {
		padding: 0;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-size: 0.875rem;
		text-decoration: underline;
		cursor: pointer;
	}
</style>
