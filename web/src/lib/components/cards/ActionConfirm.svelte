<script lang="ts">
	import type { ConfirmRequest } from '#lib/api/actions.js';
	import type { ActionName } from '#lib/api/integrations.js';
	import { t } from '#lib/i18n/index.js';

	/**
	 * The one confirmation dialog of card actions (ADR 0073 Decision 5). A view
	 * sets `request` for an action that `needsConfirm` names; the question is
	 * `actions.confirm.<action>` with the row name, and the optional note is
	 * what the card's manifest says the action does upstream. Cancel has the
	 * focus first; only the confirm button reports the action.
	 */
	let {
		request = $bindable(null),
		noteOf,
		onConfirm
	}: {
		/** Set by the view to ask; cleared when the dialog closes. */
		request: ConfirmRequest | null;
		/** What a confirmed action does upstream, shown under the question ('' for none). */
		noteOf?: (action: ActionName) => string;
		onConfirm: (target: string, action: ActionName) => void;
	} = $props();
	const uid = $props.id();

	let dialog = $state<HTMLDialogElement>();
	let cancel = $state<HTMLButtonElement>();
	const note = $derived(request ? (noteOf?.(request.action) ?? '') : '');

	// Opens when a view sets a request; the content renders before it takes the focus.
	$effect(() => {
		if (request && dialog && !dialog.open) {
			dialog.showModal();
			cancel?.focus();
		}
	});

	function confirm() {
		const r = request;
		dialog?.close();
		if (r) onConfirm(r.target, r.action);
	}
</script>

<dialog
	bind:this={dialog}
	class="confirm"
	aria-labelledby="{uid}-question"
	aria-describedby={note ? `${uid}-note` : undefined}
	onclose={() => (request = null)}
>
	{#if request}
		<p class="question" id="{uid}-question">
			{$t(`actions.confirm.${request.action}`, { name: request.name })}
		</p>
		{#if note}
			<p class="note" id="{uid}-note">{note}</p>
		{/if}
		<div class="buttons">
			<button type="button" bind:this={cancel} onclick={() => dialog?.close()}>
				{$t('actions.cancel')}
			</button>
			<button type="button" class="danger" onclick={confirm}>
				{$t(`actions.${request.action}`)}
			</button>
		</div>
	{/if}
</dialog>

<style>
	.confirm {
		max-width: min(24rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	.question {
		margin: 0 0 1rem;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	.note {
		margin: -0.5rem 0 1rem;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.buttons button {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.buttons .danger {
		border-color: var(--danger);
		background: var(--danger);
		color: #fff;
	}
</style>
