<script lang="ts">
	import { fade } from 'svelte/transition';
	import { motionMs } from '#lib/motion/motion.js';
	import { t } from '#lib/i18n/index.js';
	import { toasts, type ToastKind } from './toasts.svelte.js';

	/** The one place toasts are drawn: a status region for `ok`, an alert region for `error`. */
	const regions: { kind: ToastKind; role: 'status' | 'alert' }[] = [
		{ kind: 'ok', role: 'status' },
		{ kind: 'error', role: 'alert' }
	];

	let root: HTMLElement;
	/** What had the focus before it entered the toasts, to give it back. */
	let before: HTMLElement | null = null;

	function focusin(e: FocusEvent, id: number) {
		toasts.pause(id, 'focus');
		const from = e.relatedTarget;
		if (from instanceof HTMLElement && !root.contains(from)) before = from;
	}

	/** Closing with the keyboard must not drop the focus on the page body. */
	function close(e: MouseEvent, id: number) {
		const buttons = [...root.querySelectorAll('button')];
		const i = buttons.indexOf(e.currentTarget as HTMLButtonElement);
		const next = buttons[i + 1] ?? buttons[i - 1];
		toasts.dismiss(id);
		if (e.detail !== 0) return;
		if (next) next.focus();
		else if (before?.isConnected) before.focus();
	}
</script>

<div class="toaster" bind:this={root}>
	{#each regions as r (r.kind)}
		{@const items = toasts.items.filter((i) => i.kind === r.kind)}
		<!-- Both regions stay in the DOM, empty: a live region inserted together with its
		     content may not be announced, one that already exists is. -->
		<div class="region" role={r.role} data-testid="toasts-{r.kind}">
			{#each items as item (item.id)}
				<div
					class="toast {item.kind}"
					role="presentation"
					onpointerenter={() => toasts.pause(item.id, 'hover')}
					onpointerleave={() => toasts.resume(item.id, 'hover')}
					onfocusin={(e) => focusin(e, item.id)}
					onfocusout={() => toasts.resume(item.id, 'focus')}
					transition:fade={{ duration: motionMs('fast') }}
				>
					<span class="text">{item.text}</span>
					<button type="button" aria-label={$t('toast.close')} onclick={(e) => close(e, item.id)}>
						×
					</button>
				</div>
			{/each}
		</div>
	{/each}
</div>

<style>
	.toaster {
		position: fixed;
		inset: auto 1rem 1rem;
		z-index: 50;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 0.5rem;
		pointer-events: none;
	}
	.region {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		max-width: min(32rem, 100%);
	}
	.toast {
		display: flex;
		align-items: flex-start;
		gap: 0.75rem;
		padding: 0.5rem 0.5rem 0.5rem 0.875rem;
		border: 1px solid var(--border);
		border-left-width: 4px;
		border-radius: var(--radius-md);
		background: var(--bg);
		color: var(--fg);
		box-shadow: 0 0.25rem 1rem rgb(0 0 0 / 0.25);
		pointer-events: auto;
		overflow-wrap: anywhere;
	}
	.toast.ok {
		border-left-color: var(--accent);
	}
	.toast.error {
		border-left-color: var(--danger);
	}
	.text {
		flex: 1;
		padding-top: 0.125rem;
	}
	button {
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-size: 1.25rem;
		line-height: 1;
		padding: 0.125rem 0.375rem;
		cursor: pointer;
	}
</style>
