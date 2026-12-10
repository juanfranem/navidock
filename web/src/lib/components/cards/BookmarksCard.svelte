<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import type { BookmarksOptions } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import LinkIcon from './LinkIcon.svelte';

	let { options }: { options: BookmarksOptions } = $props();
</script>

<div class="card card-face bookmarks" data-testid="bookmarks">
	{#if options.title}<strong class="title" title={options.title}>{options.title}</strong>{/if}
	<!-- A long list scrolls, so the keyboard must reach it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<ul
		class="links"
		tabindex="0"
		aria-label={options.title || $t('edit.typeBookmarks')}
		data-testid="bookmarks-list"
	>
		{#each options.links as link, i (i)}
			{@const href = safeHref(link.url)}
			<li>
				{#if href}
					<!-- eslint-disable svelte/no-navigation-without-resolve -- external user link, not an app route -->
					<a {href} title={link.label}>
						<LinkIcon icon={link.icon} label={link.label} small />
						<span class="label">{link.label}</span>
					</a>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
				{:else}
					<span class="row" title={link.label}>
						<LinkIcon icon={link.icon} label={link.label} small />
						<span class="label">{link.label}</span>
					</span>
				{/if}
			</li>
		{/each}
	</ul>
</div>

<style>
	.card {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
		height: 100%;
		padding: 0.75rem;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		overflow: hidden;
	}
	.title {
		flex: none;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.links {
		flex: 1;
		min-height: 0;
		margin: 0;
		padding: 0;
		list-style: none;
		overflow-y: auto;
	}
	a,
	.row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.25rem;
		border-radius: var(--radius-sm);
		color: inherit;
		text-decoration: none;
	}
	a:hover,
	a:focus-visible {
		background: var(--card-surface-hover);
	}
	/* Long labels wrap instead of being cut, in narrow cards too. */
	.label {
		min-width: 0;
		overflow-wrap: anywhere;
		font-size: 0.875rem;
	}
	/* One-column cells: icon above a small label, as in the link card, so the label keeps its width. */
	@container (max-width: 8rem) {
		.card {
			padding: 0.375rem;
		}
		.title {
			font-size: 0.75rem;
		}
		a,
		.row {
			flex-direction: column;
			gap: 0.125rem;
			text-align: center;
		}
		.label {
			max-width: 100%;
			font-size: 0.75rem;
		}
	}
</style>
