<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale } from '#lib/i18n/index.js';
	import { relativeTime, type ListItem } from '#lib/integrations/views.js';
	import LevelIcon from './LevelIcon.svelte';

	/** The `list` view (ADR 0017); everything is rendered as text. */
	let {
		items,
		now,
		titleOf = (item) => item.title
	}: { items: ListItem[]; now: number; titleOf?: (item: ListItem) => string } = $props();
</script>

<ul class="list">
	{#each items as item, i (i)}
		{@const href = item.url ? safeHref(item.url) : undefined}
		{@const when = item.time ? relativeTime(item.time, now, $locale) : ''}
		{@const title = titleOf(item)}
		<li data-level={item.level}>
			<div class="head">
				{#if item.level}<LevelIcon level={item.level} />{/if}
				{#if href}
					<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the feed, not an app route -->
					<a {href} target="_blank" rel="noopener noreferrer" title={item.summary}>{title}</a>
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
	}
	li {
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
