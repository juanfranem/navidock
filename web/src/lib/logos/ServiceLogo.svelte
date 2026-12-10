<script lang="ts">
	import Glyph from '#lib/icons/Glyph.svelte';
	import { logoKind } from './logoKind.js';

	/** The logo of a service, else its category glyph, else the first letter (ADR 0087). */
	let {
		manifest,
		size = 24
	}: { manifest: { id: string; category?: string; name: string }; size?: number } = $props();

	const shown = $derived(logoKind(manifest));
</script>

<span class="tile" class:logo={shown.kind === 'logo'} style:--size="{size}px" aria-hidden="true">
	{#if shown.kind === 'logo'}
		<img
			src={shown.url}
			alt=""
			width={size - 8}
			height={size - 8}
			loading="lazy"
			decoding="async"
		/>
	{:else if shown.kind === 'glyph'}
		<Glyph id={shown.glyph} size={size - 8} />
	{:else}
		<span class="letter">{shown.letter}</span>
	{/if}
</span>

<style>
	.tile {
		display: inline-flex;
		flex: none;
		align-items: center;
		justify-content: center;
		box-sizing: border-box;
		width: var(--size);
		height: var(--size);
		border-radius: var(--radius-sm);
		background: var(--icon-bg);
		color: var(--muted);
	}
	/* Brand logos are drawn for a light page: a dark one (GitHub, Docker...) would vanish
	   on a dark plate, so a logo always sits on a light plate, whatever the theme. */
	.tile.logo {
		background: #fff;
		box-shadow: inset 0 0 0 1px rgb(0 0 0 / 10%);
	}
	img {
		object-fit: contain;
	}
	.letter {
		font-size: 0.8125rem;
		font-weight: 600;
		line-height: 1;
	}
</style>
