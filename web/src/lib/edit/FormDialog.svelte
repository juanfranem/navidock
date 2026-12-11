<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import { t } from '#lib/i18n/index.js';

	/**
	 * A modal form shown as soon as it mounts. `onapply` returns false to keep
	 * the dialog open (e.g. when a field is invalid).
	 */
	let {
		title,
		onapply,
		onclose,
		ondelete,
		deleteLabel = '',
		readonly = false,
		applyLabel = '',
		variant = 'dialog',
		preview,
		children
	}: {
		title: string;
		/** May be async (e.g. a server call); the form is disabled meanwhile. */
		onapply: () => boolean | Promise<boolean>;
		onclose: () => void;
		/** Shows a Delete button when set (existing items only). */
		ondelete?: () => void;
		deleteLabel?: string;
		/** Nothing to apply: a single Close button instead of Cancel and Apply. */
		readonly?: boolean;
		/** The submit button's text instead of "Apply" (e.g. "Install"). */
		applyLabel?: string;
		/** `panel`: a sheet on the right edge (the card editor, M22j); full width on narrow windows. */
		variant?: 'dialog' | 'panel';
		/** Panel only: shown above the fields and outside their scroll (the card preview). */
		preview?: Snippet;
		children: Snippet;
	} = $props();

	let dialog: HTMLDialogElement;
	const id = `dlg-${Math.random().toString(36).slice(2)}`;

	$effect(() => {
		// The dialog is removed rather than closed, so give focus back by hand.
		const opener = document.activeElement as HTMLElement | null;
		dialog.showModal();
		return () => {
			dialog.close();
			if (opener?.isConnected) opener.focus();
		};
	});

	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		// A dialog opened from inside another one must not submit the outer form.
		e.stopPropagation();
		if (busy) return;
		busy = true;
		let ok: boolean;
		try {
			ok = await onapply();
		} finally {
			busy = false;
		}
		if (ok) {
			onclose();
			return;
		}
		await tick();
		dialog.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
	}
</script>

<dialog
	bind:this={dialog}
	class={variant}
	aria-labelledby={id}
	oncancel={(e) => e.target === e.currentTarget && onclose()}
>
	<form onsubmit={submit} novalidate>
		<h2 {id}>{title}</h2>
		{#if preview}{@render preview()}{/if}
		<div class="fields">
			{@render children()}
		</div>
		<div class="buttons">
			{#if ondelete}
				<button type="button" class="danger" onclick={ondelete}>{deleteLabel}</button>
			{/if}
			<button type="button" class="cancel" onclick={onclose}>
				{$t(readonly ? 'form.close' : 'form.cancel')}
			</button>
			{#if !readonly}
				<button type="submit" class="primary" disabled={busy}>
					{applyLabel || $t('form.apply')}
				</button>
			{/if}
		</div>
	</form>
</dialog>

<style>
	dialog {
		width: min(28rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	/* A sheet on the right edge: as high as the window, the fields scroll, the
	   title, preview and buttons stay in reach. */
	dialog.panel {
		width: min(30rem, 100vw);
		max-width: none;
		height: 100dvh;
		max-height: none;
		margin: 0 0 0 auto;
		padding: 0;
		border-width: 0 0 0 1px;
		border-radius: 0;
	}
	dialog.panel[open] {
		display: flex;
		flex-direction: column;
		/* Slides in from the edge; the tokens are 0s with reduced motion (ADR 0086). */
		animation: panel-in var(--motion-base) var(--ease-out);
	}
	@keyframes -global-panel-in {
		from {
			opacity: 0;
			transform: translateX(2rem);
		}
	}
	dialog.panel form {
		display: flex;
		flex: 1;
		flex-direction: column;
		min-height: 0;
		padding: 1rem;
	}
	dialog.panel .fields {
		flex: 1;
		min-height: 10rem;
		overflow-y: auto;
		/* Room for focus rings at the edges of the scroll area. */
		margin-inline: -0.25rem;
		padding-inline: 0.25rem;
	}
	dialog.panel .buttons {
		padding-top: 0.75rem;
		border-top: 1px solid var(--border);
	}
	@media (max-width: 40rem) {
		dialog.panel {
			width: 100vw;
		}
	}
	h2 {
		margin: 0 0 1rem;
		font-size: 1.125rem;
	}
	form :global(label) {
		display: grid;
		gap: 0.25rem;
		margin-bottom: 0.75rem;
		font-size: 0.875rem;
	}
	form :global(label.check) {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	form :global(input:not([type='checkbox']):not([type='radio'])),
	form :global(select),
	form :global(textarea) {
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
	}
	form :global([aria-invalid='true']) {
		border-color: var(--danger);
	}
	form :global(.error) {
		display: block;
		margin: -0.5rem 0 0.75rem;
		color: var(--danger);
		font-size: 0.8125rem;
	}
	form :global(.hint) {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	form :global(.row) {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.75rem;
	}
	.buttons {
		display: flex;
		gap: 0.5rem;
	}
	button {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.cancel {
		margin-left: auto;
	}
	.danger {
		border-color: var(--danger);
		color: var(--danger);
	}
	.primary {
		background: var(--btn-bg);
		border-color: var(--btn-border);
		color: var(--btn-fg);
	}
</style>
