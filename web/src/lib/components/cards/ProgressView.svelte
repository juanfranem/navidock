<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale, t } from '#lib/i18n/index.js';
	import {
		cardImageTarget,
		cardImageURL,
		listTitle,
		percent,
		relativeTime,
		type ProgressItem
	} from '#lib/integrations/views.js';
	import type { Manifest } from '#lib/api/integrations.js';
	import StateIcon from './StateIcon.svelte';

	/**
	 * The `progress` view (ADR 0024): things under way, as text, plus a small
	 * cover beside a row that has one (ADR 0064), loaded from the card's own
	 * image route. A cover that fails to load is left out: the row stays text.
	 */
	let {
		items,
		now,
		cardId = '',
		manifest
	}: { items: ProgressItem[]; now: number; cardId?: string; manifest?: Manifest } = $props();

	/** Covers that failed to load, by target. */
	let failed = $state<Record<string, true>>({});
</script>

<ul class="progress-list">
	{#each items as item, i (i)}
		{@const title = listTitle(item, manifest, $locale)}
		{@const href = item.url ? safeHref(item.url) : undefined}
		{@const ends = item.eta ? relativeTime(item.eta, now, $locale) : ''}
		{@const target = cardImageTarget(item.image)}
		{@const cover = target && !failed[target] ? cardImageURL(cardId, target) : undefined}
		<li data-state={item.state} class:has-cover={cover}>
			{#if cover && target}
				<img
					class="cover {item.shape ?? 'poster'}"
					src={cover}
					alt=""
					loading="lazy"
					decoding="async"
					width="40"
					height={item.shape === 'square' ? 40 : 60}
					onerror={() => (failed[target] = true)}
				/>
			{/if}
			<div class="main">
				<div class="head">
					{#if item.state}<StateIcon state={item.state} />{/if}
					{#if href}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
						<a {href} target="_blank" rel="noopener noreferrer" title={item.summary}>
							{title}
						</a>
					{:else}
						<span class="title" title={item.summary}>{title}</span>
					{/if}
				</div>
				{#if item.subtitle}<span class="sub">{item.subtitle}</span>{/if}
				{#if item.progress !== undefined}
					<div class="bar">
						<progress
							max="100"
							value={item.progress}
							aria-label={$t('integration.progressOf', { title })}
						></progress>
						<span class="pct" aria-hidden="true">{percent(item.progress, $locale)}</span>
					</div>
				{/if}
				{#if item.eta && ends}
					<span class="sub">
						<time datetime={item.eta}>{$t('integration.eta', { when: ends })}</time>
					</span>
				{/if}
			</div>
		</li>
	{/each}
</ul>

<style>
	.progress-list {
		display: grid;
		/* minmax(0, …): the default <progress> width must not widen the card. */
		grid-template-columns: minmax(0, 1fr);
		gap: 0.625rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 0.875rem;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		min-width: 0;
	}
	/* A cover beside the row (ADR 0064); without one the row is as it was. */
	li.has-cover {
		grid-template-columns: 2.5rem minmax(0, 1fr);
		gap: 0.5rem;
		align-items: start;
	}
	.main {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.125rem;
		min-width: 0;
	}
	.cover {
		display: block;
		width: 2.5rem;
		height: auto;
		border-radius: var(--radius-xs);
		background: var(--border);
		object-fit: cover;
	}
	.cover.poster {
		aspect-ratio: 2 / 3;
	}
	.cover.square {
		aspect-ratio: 1;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		min-width: 0;
	}
	a,
	.title {
		min-width: 0;
		overflow: hidden;
		color: inherit;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	a {
		text-decoration: none;
	}
	a:hover,
	a:focus-visible {
		text-decoration: underline;
	}
	.sub {
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.bar {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	progress {
		flex: 1;
		width: 0;
		min-width: 0;
		height: 0.375rem;
		border: 0;
		border-radius: 999px;
		background: var(--border);
		accent-color: var(--accent);
		appearance: none;
		overflow: hidden;
	}
	progress::-webkit-progress-bar {
		border-radius: 999px;
		background: var(--border);
	}
	progress::-webkit-progress-value {
		border-radius: 999px;
		background: var(--accent);
	}
	progress::-moz-progress-bar {
		border-radius: 999px;
		background: var(--accent);
	}
	li[data-state='paused'] progress::-webkit-progress-value {
		background: var(--muted);
	}
	li[data-state='paused'] progress::-moz-progress-bar {
		background: var(--muted);
	}
	.pct {
		flex-shrink: 0;
		color: var(--muted);
		font-size: 0.75rem;
		font-variant-numeric: tabular-nums;
	}
</style>
