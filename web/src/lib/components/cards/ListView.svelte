<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { remoteImagesBlocked } from '#lib/config/remoteImages.js';
	import { locale } from '#lib/i18n/index.js';
	import { listImage, relativeTime, styledTime, type ListItem } from '#lib/integrations/views.js';
	import LevelIcon from './LevelIcon.svelte';

	/**
	 * The `list` view (ADR 0017); everything is rendered as text, plus an
	 * image per item: a YouTube thumbnail (M7e) or a news picture (ADR 0067)
	 * only while remote images are allowed (otherwise no <img> exists, so
	 * nothing is requested), or an image of the card from its same-origin
	 * route (ADR 0047).
	 */
	let {
		items,
		now,
		titleOf = (item) => item.title,
		cardId = ''
	}: {
		items: ListItem[];
		now: number;
		titleOf?: (item: ListItem) => string;
		cardId?: string;
	} = $props();

	const blockRemote = $derived(remoteImagesBlocked());
	/** Thumbnails that failed to load; their rows fall back to text only. */
	let failed = $state<Record<string, true>>({});
</script>

<ul class="list">
	{#each items as item, i (i)}
		{@const href = item.url ? safeHref(item.url) : undefined}
		{@const when = !item.time
			? ''
			: item.timeStyle
				? styledTime(item.time, item.timeStyle, now, $locale)
				: relativeTime(item.time, now, $locale)}
		{@const title = titleOf(item)}
		{@const img = listImage(item.image, cardId)}
		{@const image = img && !(img.remote && blockRemote) && !failed[img.src] ? img.src : undefined}
		<li data-level={item.level} class:has-image={image}>
			{#if image}
				<img
					class="thumb"
					src={image}
					alt=""
					loading="lazy"
					referrerpolicy="no-referrer"
					width="96"
					height="54"
					onerror={() => (failed[image] = true)}
				/>
			{/if}
			<div class="text">
				<div class="head">
					{#if item.level}<LevelIcon level={item.level} />{/if}
					{#if href}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the feed, not an app route -->
						<a {href} target="_blank" rel="noopener noreferrer" title={item.summary}>
							{title}
						</a>
					{:else}
						<span class="title" title={item.summary}>{title}</span>
					{/if}
				</div>
				{#if item.source || when}
					<span class="meta">
						{item.source ?? ''}{item.source && when ? ' · ' : ''}{#if item.time && when}<time
								datetime={item.time}
							>
								{when}
							</time>{/if}
					</span>
				{/if}
			</div>
		</li>
	{/each}
</ul>

<style>
	.list {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 0.875rem;
		/* Thumbnails follow the list's own width, not the window's. */
		container-type: inline-size;
	}
	li {
		display: grid;
		min-width: 0;
	}
	li.has-image {
		grid-template-columns: 96px minmax(0, 1fr);
		gap: 0.5rem;
		align-items: start;
	}
	.text {
		display: grid;
		gap: 0.125rem;
		min-width: 0;
	}
	.head {
		display: flex;
		align-items: flex-start;
		gap: 0.375rem;
		min-width: 0;
	}
	.head > :global(.level) {
		margin-top: 0.15rem;
	}
	.thumb {
		display: block;
		width: 96px;
		height: 54px;
		border-radius: var(--radius-xs);
		background: var(--border);
		object-fit: cover;
	}
	/* Too narrow for a thumbnail and a readable title: text only. */
	@container (max-width: 16rem) {
		li.has-image {
			grid-template-columns: minmax(0, 1fr);
		}
		.thumb {
			display: none;
		}
	}
	a,
	.title {
		min-width: 0;
		display: -webkit-box;
		overflow: hidden;
		color: inherit;
		line-clamp: 2;
		-webkit-line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow-wrap: anywhere;
	}
	a {
		text-decoration: none;
	}
	a:hover,
	a:focus-visible {
		text-decoration: underline;
	}
	.meta {
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
</style>
