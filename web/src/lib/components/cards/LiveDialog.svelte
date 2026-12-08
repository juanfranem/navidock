<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import { liveRefresher, type LiveRefresher } from '#lib/integrations/live.js';
	import { cardImageURL, type ImageData } from '#lib/integrations/views.js';

	/**
	 * The live camera view (ADR 0048, ADR 0033 Q8 = A): a modal dialog with the
	 * card's snapshot asked for again 2 s after each frame, while it is open,
	 * the page is visible and it is not paused. Mounted only while open; on
	 * unmount it stops and gives focus back to what opened it.
	 */
	let {
		image,
		cardId,
		name,
		onclose
	}: { image: ImageData; cardId: string; name: string; onclose: () => void } = $props();

	let dialog: HTMLDialogElement;
	const id = `live-${Math.random().toString(36).slice(2)}`;
	let v = $state(0);
	let failed = $state(false);
	let paused = $state(false);
	let updated = $state<Date | null>(null);
	let refresher: LiveRefresher | undefined;

	$effect(() => {
		const opener = document.activeElement as HTMLElement | null;
		dialog.showModal();
		const r = liveRefresher({ reload: () => (v += 1) });
		refresher = r;
		return () => {
			r.stop();
			dialog.close();
			if (opener?.isConnected) opener.focus();
		};
	});

	const src = $derived(cardImageURL(cardId, image.target, v, true));

	function settled(ok: boolean) {
		failed = !ok;
		if (ok) updated = new Date();
		refresher?.settled();
	}

	function toggle() {
		if (!refresher) return;
		if (refresher.paused) refresher.resume();
		else refresher.pause();
		paused = refresher.paused;
	}
</script>

<dialog
	bind:this={dialog}
	aria-labelledby={id}
	oncancel={(e) => e.target === e.currentTarget && onclose()}
>
	<div class="head">
		<h2 {id}>{name}</h2>
		<button type="button" onclick={toggle}>
			{$t(paused ? 'integration.live.resume' : 'integration.live.pause')}
		</button>
		<button type="button" onclick={onclose}>{$t('form.close')}</button>
	</div>
	<figure class:failed>
		<img
			{src}
			alt={$t('integration.image.alt', { name })}
			width="853"
			height="480"
			onload={() => settled(true)}
			onerror={() => settled(false)}
		/>
	</figure>
	<p class="foot">
		{#if paused}
			<span role="status">{$t('integration.live.paused')}</span>
		{:else if failed}
			<span role="status">{$t('integration.image.failed')}</span>
		{/if}
		{#if updated}
			<span class="muted">
				{$t('integration.live.updated', { time: updated.toLocaleTimeString($locale) })}
			</span>
		{/if}
	</p>
</dialog>

<style>
	dialog {
		width: min(60rem, calc(100vw - 2rem));
		padding: 1rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 0.75rem;
	}
	h2 {
		flex: 1;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		font-size: 1.125rem;
		white-space: nowrap;
		text-overflow: ellipsis;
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
	figure {
		position: relative;
		margin: 0;
	}
	img {
		display: block;
		width: 100%;
		height: auto;
		max-height: calc(100vh - 10rem);
		border-radius: var(--radius-sm);
		background: var(--border);
		object-fit: contain;
	}
	/* The failed frame is kept (the next one replaces it) but not drawn broken. */
	.failed img {
		opacity: 0;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
		min-height: 1.25rem;
		margin: 0.5rem 0 0;
		font-size: 0.875rem;
	}
	.muted {
		color: var(--muted);
	}
</style>
