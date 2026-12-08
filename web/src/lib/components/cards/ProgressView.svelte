<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { percent, relativeTime, type ProgressItem } from '#lib/integrations/views.js';
	import StateIcon from './StateIcon.svelte';

	/** The `progress` view (ADR 0024): things under way; everything is rendered as text. */
	let { items, now }: { items: ProgressItem[]; now: number } = $props();
</script>

<ul class="progress-list">
	{#each items as item, i (i)}
		{@const href = item.url ? safeHref(item.url) : undefined}
		{@const ends = item.eta ? relativeTime(item.eta, now, $locale) : ''}
		<li data-state={item.state}>
			<div class="head">
				{#if item.state}<StateIcon state={item.state} />{/if}
				{#if href}
					<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
					<a {href} target="_blank" rel="noopener noreferrer" title={item.summary}>{item.title}</a>
				{:else}
					<span class="title" title={item.summary}>{item.title}</span>
				{/if}
			</div>
			{#if item.subtitle}<span class="sub">{item.subtitle}</span>{/if}
			{#if item.progress !== undefined}
				<div class="bar">
					<progress
						max="100"
						value={item.progress}
						aria-label={$t('integration.progressOf', { title: item.title })}
					></progress>
					<span class="pct" aria-hidden="true">{percent(item.progress, $locale)}</span>
				</div>
			{/if}
			{#if item.eta && ends}
				<span class="sub">
					<time datetime={item.eta}>{$t('integration.eta', { when: ends })}</time>
				</span>
			{/if}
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
		gap: 0.125rem;
		min-width: 0;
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
