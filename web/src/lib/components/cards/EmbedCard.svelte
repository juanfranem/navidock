<script lang="ts">
	import { configState } from '#lib/config/state.svelte.js';
	import type { EmbedOptions } from '#lib/config/types.js';
	import { t } from '#lib/i18n/index.js';
	import { EMBED_REFERRER_POLICY, EMBED_SANDBOX, embedSrc } from './embed.js';

	let { options }: { options: EmbedOptions } = $props();

	// No address means the server hid it: a private card seen by a guest.
	const src = $derived(embedSrc(options.url));
</script>

<div class="card card-face embed" data-testid="embed">
	{#if src && configState.needsReload}
		<!-- The page policy lacks this origin until the reload that is under way: no frame yet. -->
	{:else if src}
		{#if options.title}<span class="title" title={options.title}>{options.title}</span>{/if}
		<iframe
			{src}
			title={options.title || $t('embed.frameTitle')}
			sandbox={EMBED_SANDBOX}
			referrerpolicy={EMBED_REFERRER_POLICY}
			loading="lazy"
		></iframe>
	{:else}
		<span class="notice" data-testid="embed-hidden">
			{$t('integration.error.sign_in_required')}
		</span>
	{/if}
</div>

<style>
	.card {
		display: flex;
		flex-direction: column;
		height: 100%;
		padding: 0.25rem;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		overflow: hidden;
	}
	iframe {
		flex: 1;
		min-height: 0;
		width: 100%;
		border: 0;
		border-radius: var(--radius-lg);
		background: #fff;
	}
	.title {
		padding: 0.125rem 0.5rem;
		overflow: hidden;
		color: var(--muted);
		font-size: 0.8125rem;
		line-height: 1rem;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.notice {
		margin: auto;
		padding: 0.5rem;
		color: var(--muted);
		font-size: 0.875rem;
		text-align: center;
	}
</style>
