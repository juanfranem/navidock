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
</script>

<div class="toaster">
	{#each regions as r (r.kind)}
		{@const items = toasts.items.filter((i) => i.kind === r.kind)}
		<!-- An alert is announced when it appears, so it exists only while it has messages; the
		     status region stays so that screen readers already watch it. -->
		{#if r.kind === 'ok' || items.length > 0}
			<div class="region" role={r.role} data-testid="toasts-{r.kind}">
				{#each items as item (item.id)}
					<div
						class="toast {item.kind}"
						role="presentation"
						onpointerenter={() => toasts.pause(item.id)}
						onpointerleave={() => toasts.resume(item.id)}
						onfocusin={() => toasts.pause(item.id)}
						onfocusout={() => toasts.resume(item.id)}
						transition:fade={{ duration: motionMs('fast') }}
					>
						<span class="text">{item.text}</span>
						<button
							type="button"
							aria-label={$t('toast.close')}
							onclick={() => toasts.dismiss(item.id)}
						>
							×
						</button>
					</div>
				{/each}
			</div>
		{/if}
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
