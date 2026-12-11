<script lang="ts">
	import { t } from '#lib/i18n/index.js';

	/**
	 * Edit, Duplicate and Delete over a card in edit mode (M22k). Shown while the
	 * pointer is over the cell or focus is inside it, and always without hover.
	 * The buttons are named with the card's title.
	 */
	let {
		label,
		canEdit = true,
		onedit,
		onduplicate,
		ondelete
	}: {
		label: string;
		/** False for a card type the editor cannot open (a missing plugin, say). */
		canEdit?: boolean;
		onedit: () => void;
		onduplicate: () => void;
		ondelete: () => void;
	} = $props();
</script>

<div class="actions" role="group" aria-label={$t('edit.cardActions', { label })}>
	<button
		type="button"
		aria-label={$t('edit.cardEdit', { label })}
		title={$t('edit.cardEdit', { label })}
		disabled={!canEdit}
		onclick={onedit}
	>
		✎
	</button>
	<button
		type="button"
		aria-label={$t('edit.cardDuplicate', { label })}
		title={$t('edit.cardDuplicate', { label })}
		onclick={onduplicate}
	>
		⧉
	</button>
	<button
		type="button"
		class="danger"
		aria-label={$t('edit.cardDelete', { label })}
		title={$t('edit.cardDelete', { label })}
		onclick={ondelete}
	>
		✕
	</button>
</div>

<style>
	.actions {
		position: absolute;
		top: 0.25rem;
		right: 0.25rem;
		z-index: 2;
		display: flex;
		gap: 0.25rem;
		opacity: 0;
		transition: opacity var(--motion-fast) var(--ease-out);
	}
	/* The cell is the parent: :global lets the parent's state show the overlay. */
	:global(.cell:hover) > .actions,
	:global(.cell:focus-within) > .actions,
	.actions:focus-within {
		opacity: 1;
	}
	@media (hover: none) {
		.actions {
			opacity: 1;
		}
	}
	button:disabled {
		opacity: 0.4;
		cursor: not-allowed;
	}
	button {
		min-width: 1.75rem;
		height: 1.75rem;
		padding: 0 0.375rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		line-height: 1;
		cursor: pointer;
	}
	button:hover,
	button:focus-visible {
		border-color: var(--accent);
	}
	.danger:hover,
	.danger:focus-visible {
		border-color: var(--danger);
		color: var(--danger);
	}

	/* A narrow cell (1x1, 72 px high): three 24 px targets (WCAG 2.2 target size)
	 * stack flush in the right edge, with no gap, so none overlaps another; the
	 * resize handle moves to the bottom-left corner (EditBoard). */
	@container (max-width: 8rem) {
		.actions {
			top: 0;
			right: 0;
			flex-direction: column;
			gap: 0;
		}
		button {
			min-width: 1.5rem;
			height: 1.5rem;
			padding: 0;
			font-size: 0.75rem;
		}
	}
</style>
