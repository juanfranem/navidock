<script lang="ts">
	import { onDestroy } from 'svelte';
	import { safeHref } from '#lib/config/links.js';
	import { locale } from '#lib/i18n/index.js';
	import {
		cardImageTarget,
		cardImageURL,
		posterKeys,
		relativeTime,
		type PosterItem
	} from '#lib/integrations/views.js';

	/**
	 * The `posters` view (ADR 0064): a wrapping grid of covers. A cover comes
	 * only from the card's own image route (a `card-image:` reference), never
	 * from another host. Without one (a guest, an item with no artwork, a load
	 * that failed) the tile keeps its size and shows the title in the cover's
	 * place. A cover that fails to load is requested once more after 2 s, then
	 * left as it is until the card's value is fetched again (`version`).
	 */
	let {
		items,
		now,
		cardId,
		version = '',
		frozen = false,
		art = $bindable()
	}: {
		items: PosterItem[];
		now: number;
		cardId: string;
		version?: string;
		/** Edit mode: no cover is requested, the text placeholder shows instead. */
		frozen?: boolean;
		/** The URL of the first cover that loads, for the card's backdrop (M22i); never a new request. */
		art?: string;
	} = $props();

	/** Per cover: waiting to retry, retrying, or given up; no entry while it loads for the first time. */
	type Phase = 'wait' | 'retry' | 'dead';
	/** One entry per target, remembered with the version it belongs to: an entry of an older version counts as none. */
	let phases = $state<Record<string, { v: string; phase: Phase }>>({});
	const timers: ReturnType<typeof setTimeout>[] = [];
	onDestroy(() => timers.forEach(clearTimeout));

	const phaseOf = (target: string): Phase | undefined =>
		phases[target]?.v === version ? phases[target].phase : undefined;

	function failed(target: string) {
		const phase = phaseOf(target);
		// Several tiles may share a cover: only the first error of each round
		// counts, so a cover that never loads is asked for twice, not forever.
		if (phase === 'wait' || phase === 'dead') return;
		if (phase === 'retry') {
			phases[target] = { v: version, phase: 'dead' };
			return;
		}
		phases[target] = { v: version, phase: 'wait' };
		const timer = setTimeout(() => {
			timers.splice(timers.indexOf(timer), 1);
			if (phaseOf(target) === 'wait') phases[target] = { v: version, phase: 'retry' };
		}, 2000);
		timers.push(timer);
	}

	/** The route URL of an item's cover, or undefined when the tile shows its placeholder. */
	function coverSrc(item: PosterItem): string | undefined {
		const target = cardImageTarget(item.image);
		if (!target || frozen) return undefined;
		const s = phaseOf(target);
		if (s === 'wait' || s === 'dead') return undefined;
		return cardImageURL(cardId, target, s === 'retry' ? 1 : undefined);
	}

	const keys = $derived(posterKeys(items));
	// The backdrop reuses the first cover that has loaded, by its own URL: the browser
	// has it already, so it is no new request (a cover that failed is never used).
	let loaded = $state<Record<string, string>>({});
	$effect(() => {
		art = items
			.map((item) => {
				const target = cardImageTarget(item.image);
				const src = coverSrc(item);
				return target && src && loaded[target] === src ? src : undefined;
			})
			.find((s) => s !== undefined);
		return () => (art = undefined);
	});
</script>

{#snippet tile(item: PosterItem)}
	{@const src = coverSrc(item)}
	{@const shape = item.shape ?? 'poster'}
	{@const when = item.time ? relativeTime(item.time, now, $locale) : ''}
	{@const target = cardImageTarget(item.image)}
	<div class="cover {shape}">
		{#if src && target}
			<img
				{src}
				alt=""
				loading="lazy"
				decoding="async"
				width="104"
				height={shape === 'square' ? 104 : 156}
				onload={() => (loaded[target] = src)}
				onerror={() => failed(target)}
			/>
		{:else}
			<!-- The title is repeated below as the tile's name: this one is decoration. -->
			<span class="placeholder" aria-hidden="true">{item.title}</span>
		{/if}
	</div>
	<span class="title">{item.title}</span>
	{#if item.subtitle}<span class="meta">{item.subtitle}</span>{/if}
	{#if item.time && when}
		<span class="meta"><time datetime={item.time}>{when}</time></span>
	{/if}
{/snippet}

<ul class="posters">
	{#each items as item, i (keys[i])}
		{@const href = item.url ? safeHref(item.url) : undefined}
		<li>
			{#if href}
				<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
				<a class="tile" {href} target="_blank" rel="noopener noreferrer">{@render tile(item)}</a>
			{:else}
				<div class="tile">{@render tile(item)}</div>
			{/if}
		</li>
	{/each}
</ul>

<style>
	.posters {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(5.5rem, 1fr));
		/* Rows align to the top: a square cover is shorter than a poster. */
		align-items: start;
		gap: 0.75rem 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 0.8125rem;
	}
	li {
		min-width: 0;
	}
	.tile {
		display: grid;
		gap: 0.125rem;
		min-width: 0;
		color: inherit;
		text-decoration: none;
	}
	a.tile:hover .title,
	a.tile:focus-visible .title {
		text-decoration: underline;
	}
	.cover {
		display: block;
		overflow: hidden;
		width: 100%;
		margin-bottom: 0.25rem;
		border-radius: var(--radius-xs);
		background: var(--border);
	}
	.cover.poster {
		aspect-ratio: 2 / 3;
	}
	.cover.square {
		aspect-ratio: 1;
	}
	img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.placeholder {
		display: -webkit-box;
		padding: 0.5rem;
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		line-clamp: 4;
		-webkit-line-clamp: 4;
		-webkit-box-orient: vertical;
		overflow-wrap: anywhere;
	}
	.title {
		display: -webkit-box;
		overflow: hidden;
		font-weight: 500;
		line-clamp: 2;
		-webkit-line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow-wrap: anywhere;
	}
	.meta {
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
</style>
