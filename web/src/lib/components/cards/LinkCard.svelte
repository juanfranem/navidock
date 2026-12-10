<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import type { LinkOptions } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import { statusState } from '#lib/status/state.svelte.js';
	import LinkFace from './LinkFace.svelte';

	let { id, options }: { id: string; options: LinkOptions } = $props();

	const href = $derived(safeHref(options.url));
	const status = $derived(options.status ? statusState.results[id] : undefined);
	const statusLabel = $derived(
		!status
			? $t('status.unknown')
			: status.state === 'up'
				? $t('status.up', { ms: status.latencyMs })
				: $t('status.down')
	);
</script>

{#if href}
	<!-- eslint-disable svelte/no-navigation-without-resolve -- external user link, not an app route -->
	<a
		class="card card-face link"
		{href}
		title={options.label}
		target={options.newTab ? '_blank' : undefined}
		rel={options.newTab ? 'noopener noreferrer' : undefined}
	>
		<LinkFace {options} />
		{@render dot()}
	</a>
	<!-- eslint-enable svelte/no-navigation-without-resolve -->
{:else}
	<div class="card card-face link" title={options.label}><LinkFace {options} />{@render dot()}</div>
{/if}

{#snippet dot()}
	{#if options.status}
		<span
			class="dot {status?.state ?? 'unknown'}"
			role="img"
			aria-label={statusLabel}
			title={statusLabel}
			data-testid="status"
		></span>
	{/if}
{/snippet}

<style>
	.card {
		position: relative;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		height: 100%;
		padding: 0.75rem;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		color: inherit;
		text-decoration: none;
		overflow: hidden;
	}
	.dot {
		position: absolute;
		top: 0.5rem;
		right: 0.5rem;
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 50%;
		background: var(--muted);
		box-shadow: 0 0 0 2px var(--card-bg);
	}
	.dot.up {
		background: var(--ok);
	}
	.dot.down {
		background: var(--danger);
	}
	a.card {
		transition:
			transform var(--motion-fast) var(--ease-out),
			box-shadow var(--motion-fast) var(--ease-out),
			background-color var(--motion-fast) var(--ease-out);
	}
	a.card:hover,
	a.card:focus-visible {
		background: var(--card-surface-hover);
	}
	/* Only a card whose whole face is a link lifts (ADR 0086). */
	@media (hover: hover) {
		a.card:hover {
			transform: translateY(-2px);
			box-shadow:
				var(--card-shadow),
				0 0.25rem 0.75rem rgb(0 0 0 / 0.18);
		}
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
