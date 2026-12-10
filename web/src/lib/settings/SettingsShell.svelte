<script lang="ts">
	import type { Snippet } from 'svelte';
	import { resolve } from '$app/paths';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import type { Section } from './sections.js';

	/** The side menu (a row of tabs on narrow screens) and the section's content. */
	let {
		sections,
		current,
		children
	}: { sections: readonly Section[]; current: Section; children: Snippet } = $props();
</script>

<div class="shell">
	<nav aria-label={$t('settings.nav')}>
		<ul>
			{#each sections as s (s)}
				<li>
					<a
						href={resolve('/settings/[section]', { section: s })}
						aria-current={s === current ? 'page' : undefined}
					>
						{$t(`settings.${s}` as MessageKey)}
					</a>
				</li>
			{/each}
		</ul>
	</nav>
	<section class="content">
		{@render children()}
	</section>
</div>

<style>
	.shell {
		display: grid;
		grid-template-columns: 12rem minmax(0, 1fr);
		gap: 1.5rem;
		align-items: start;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	a {
		display: block;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-md);
		color: inherit;
		text-decoration: none;
	}
	a[aria-current='page'] {
		background: var(--card-bg);
		font-weight: 600;
		box-shadow: inset 3px 0 0 var(--accent);
	}
	.content {
		min-width: 0;
		max-width: 48rem;
	}
	@media (max-width: 40rem) {
		.shell {
			grid-template-columns: minmax(0, 1fr);
			gap: 1rem;
		}
		ul {
			display: flex;
			gap: 0.25rem;
			overflow-x: auto;
			border-bottom: 1px solid var(--border);
		}
		a[aria-current='page'] {
			box-shadow: inset 0 -3px 0 var(--accent);
			border-radius: var(--radius-md) var(--radius-md) 0 0;
		}
	}
</style>
