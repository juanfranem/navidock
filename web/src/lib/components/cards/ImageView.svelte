<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import { cardImageURL, type ImageData } from '#lib/integrations/views.js';
	import LiveDialog from './LiveDialog.svelte';

	/**
	 * The `image` view (ADR 0047): one image of the card (a camera snapshot)
	 * from the card's same-origin image route, reloaded every REFRESH_MS while
	 * the page is visible, and at once when the page becomes visible again. A
	 * failed load shows a text; the next reload retries. When `interactive`
	 * (not in edit mode) the snapshot opens the live view (M6e, ADR 0048).
	 */
	let {
		image,
		cardId,
		title,
		interactive = false
	}: { image: ImageData; cardId: string; title: string; interactive?: boolean } = $props();
	const name = $derived(image.alt ?? title);
	let open = $state(false);

	const REFRESH_MS = 10_000;
	let tick = $state(0);
	let failed = $state(false);

	$effect(() => {
		const reload = () => {
			if (document.visibilityState === 'visible') tick += 1;
		};
		const id = setInterval(reload, REFRESH_MS);
		document.addEventListener('visibilitychange', reload);
		return () => {
			clearInterval(id);
			document.removeEventListener('visibilitychange', reload);
		};
	});

	const src = $derived(cardImageURL(cardId, image.target, tick));
</script>

{#snippet snapshot()}
	<img
		{src}
		alt={$t('integration.image.alt', { name })}
		loading="lazy"
		width="640"
		height="360"
		onload={() => (failed = false)}
		onerror={() => (failed = true)}
	/>
{/snippet}

<figure class="image" class:failed>
	{#if interactive}
		<button
			type="button"
			class="open"
			aria-haspopup="dialog"
			aria-label={$t('integration.live.open', { name })}
			onclick={() => (open = true)}
		>
			{@render snapshot()}
		</button>
	{:else}
		{@render snapshot()}
	{/if}
	{#if failed}
		<figcaption class="muted" role="status">{$t('integration.image.failed')}</figcaption>
	{/if}
</figure>
{#if open && interactive}
	<LiveDialog {image} {cardId} {name} onclose={() => (open = false)} />
{/if}

<style>
	.image {
		display: flex;
		flex: 1;
		align-items: center;
		justify-content: center;
		position: relative;
		min-height: 0;
		margin: 0;
	}
	.open {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 100%;
		height: 100%;
		padding: 0;
		border: 0;
		border-radius: var(--radius-sm);
		background: none;
		color: inherit;
		cursor: zoom-in;
	}
	.open:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	img {
		display: block;
		width: auto;
		max-width: 100%;
		height: auto;
		max-height: 100%;
		border-radius: var(--radius-sm);
		background: var(--border);
		object-fit: contain;
	}
	/* Kept in the page (and in layout, so a lazy image still loads) for the
	   next reload to retry, but not drawn broken. */
	.failed img {
		position: absolute;
		width: 1px;
		height: 1px;
		opacity: 0;
	}
	.muted {
		color: var(--muted);
		font-size: 0.875rem;
	}
</style>
