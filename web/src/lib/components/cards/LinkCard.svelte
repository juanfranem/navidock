<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import type { LinkOptions } from '#lib/config/types.js';
	import LinkFace from './LinkFace.svelte';

	let { options }: { options: LinkOptions } = $props();

	const href = $derived(safeHref(options.url));
</script>

{#if href}
	<!-- eslint-disable svelte/no-navigation-without-resolve -- external user link, not an app route -->
	<a
		class="card link"
		{href}
		title={options.label}
		target={options.newTab ? '_blank' : undefined}
		rel={options.newTab ? 'noopener noreferrer' : undefined}
	>
		<LinkFace {options} />
	</a>
	<!-- eslint-enable svelte/no-navigation-without-resolve -->
{:else}
	<div class="card link" title={options.label}><LinkFace {options} /></div>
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
	/* Narrow cells: icon above a small label so the label stays visible. */
	@container (max-width: 8rem) {
		.card {
			flex-direction: column;
			justify-content: center;
			gap: 0.25rem;
			padding: 0.375rem;
		}
	}
</style>
