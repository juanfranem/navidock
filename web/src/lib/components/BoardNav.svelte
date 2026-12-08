<script lang="ts">
	import { resolve } from '$app/paths';
	import { t } from '#lib/i18n/index.js';
	import type { Board } from '#lib/config/types.js';

	let { boards, activeSlug }: { boards: Board[]; activeSlug: string | undefined } = $props();
</script>

{#if boards.length > 0}
	<nav aria-label={$t('nav.boards')}>
		<ul>
			{#each boards as board (board.id)}
				<li>
					<a
						href={resolve('/b/[slug]', { slug: board.slug })}
						aria-current={board.slug === activeSlug ? 'page' : undefined}
					>
						{board.title}
					</a>
				</li>
			{/each}
		</ul>
	</nav>
{/if}

<style>
	ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	a {
		display: block;
		padding: 0.375rem 0.75rem;
		border-radius: var(--radius-pill);
		color: inherit;
		text-decoration: none;
	}
	a:hover,
	a:focus-visible {
		background: var(--card-bg-hover);
	}
	a[aria-current='page'] {
		background: var(--btn-bg);
		box-shadow: var(--btn-ring);
		color: var(--btn-fg);
	}
</style>
