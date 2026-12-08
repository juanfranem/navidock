<script lang="ts">
	import { iconKind } from '#lib/config/links.js';
	import { remoteImagesBlocked } from '#lib/config/remoteImages.js';

	/**
	 * The icon of a link: an image, short text such as an emoji, or the label's
	 * first letter. Remote images only load while the dashboard allows them.
	 * Shared by the link card and the bookmarks card.
	 */
	let { icon, label, small = false }: { icon?: string; label: string; small?: boolean } = $props();

	/** The icon URL that failed to load; a new URL gets a fresh try. */
	let failedSrc = $state<string>();
	const blockRemote = $derived(remoteImagesBlocked());
	const kind = $derived(failedSrc === icon ? 'letter' : iconKind(icon, blockRemote));
	const letter = $derived(label.trim().charAt(0).toUpperCase());
</script>

<span class="icon" class:small aria-hidden="true">
	{#if kind === 'image'}
		<img src={icon} alt="" loading="lazy" onerror={() => (failedSrc = icon)} />
	{:else if kind === 'text'}
		{icon}
	{:else}
		{letter}
	{/if}
</span>

<style>
	.icon {
		flex: none;
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: var(--radius-md);
		background: var(--icon-bg);
		font-size: 1.25rem;
		font-weight: 600;
	}
	.icon img {
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
	.icon.small {
		width: 1.5rem;
		height: 1.5rem;
		font-size: 0.875rem;
	}
	/* Narrow cells: smaller icon (the card stacks icon and label). */
	@container (max-width: 8rem) {
		.icon:not(.small) {
			width: 2rem;
			height: 2rem;
			font-size: 1rem;
		}
	}
</style>
