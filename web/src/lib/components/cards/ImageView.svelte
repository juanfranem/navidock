<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import { cardImageURL, type ImageData } from '#lib/integrations/views.js';

	/**
	 * The `image` view (ADR 0047): one image of the card (a camera snapshot)
	 * from the card's same-origin image route, reloaded every REFRESH_MS while
	 * the page is visible, and at once when the page becomes visible again. A
	 * failed load shows a text; the next reload retries.
	 */
	let { image, cardId, title }: { image: ImageData; cardId: string; title: string } = $props();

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

<figure class="image" class:failed>
	<img
		{src}
		alt={$t('integration.image.alt', { name: image.alt ?? title })}
		loading="lazy"
		width="640"
		height="360"
		onload={() => (failed = false)}
		onerror={() => (failed = true)}
	/>
	{#if failed}
		<figcaption class="muted" role="status">{$t('integration.image.failed')}</figcaption>
	{/if}
</figure>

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
	img {
		display: block;
		width: auto;
		max-width: 100%;
		height: auto;
		max-height: 100%;
		border-radius: 0.375rem;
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
