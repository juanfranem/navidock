<script lang="ts">
	import { iconKind, safeHref } from '#lib/config/links.js';
	import type { LinkOptions } from '#lib/config/types.js';

	let { options }: { options: LinkOptions } = $props();

	/** The icon URL that failed to load; a new URL gets a fresh try. */
	let failedSrc = $state<string>();
	const href = $derived(safeHref(options.url));
	const kind = $derived(failedSrc === options.icon ? 'letter' : iconKind(options.icon));
	const letter = $derived(options.label.trim().charAt(0).toUpperCase());
</script>

{#snippet body()}
	<span class="icon" aria-hidden="true">
		{#if kind === 'image'}
			<img src={options.icon} alt="" loading="lazy" onerror={() => (failedSrc = options.icon)} />
		{:else if kind === 'text'}
			{options.icon}
		{:else}
			{letter}
		{/if}
	</span>
	<span class="label">{options.label}</span>
{/snippet}

{#if href}
	<!-- eslint-disable svelte/no-navigation-without-resolve -- external user link, not an app route -->
	<a
		class="card link"
		{href}
		title={options.label}
		target={options.newTab ? '_blank' : undefined}
		rel={options.newTab ? 'noopener noreferrer' : undefined}
	>
		{@render body()}
	</a>
	<!-- eslint-enable svelte/no-navigation-without-resolve -->
{:else}
	<div class="card link" title={options.label}>{@render body()}</div>
{/if}

<style>
	.card {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		height: 100%;
		padding: 0.75rem;
		border-radius: 0.75rem;
		background: var(--card-bg);
		color: inherit;
		text-decoration: none;
		overflow: hidden;
	}
	a.card:hover,
	a.card:focus-visible {
		background: var(--card-bg-hover);
	}
	.icon {
		flex: none;
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: 0.5rem;
		background: var(--icon-bg);
		font-size: 1.25rem;
		font-weight: 600;
	}
	.icon img {
		width: 100%;
		height: 100%;
		object-fit: contain;
	}
	.label {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	/* Narrow cells: icon above a small label so the label stays visible. */
	@container (max-width: 8rem) {
		.card {
			flex-direction: column;
			justify-content: center;
			gap: 0.25rem;
			padding: 0.375rem;
		}
		.icon {
			width: 2rem;
			height: 2rem;
			font-size: 1rem;
		}
		.label {
			max-width: 100%;
			font-size: 0.75rem;
		}
	}
</style>
