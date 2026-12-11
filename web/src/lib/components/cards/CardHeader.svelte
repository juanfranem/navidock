<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import type { CardStatus } from '#lib/integrations/cardStatus.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';

	/**
	 * The header every integration card shares (M22i): the service's logo (or its
	 * fallback), the card's title and a status dot. The dot says its state in
	 * words too, for screen readers and as a tooltip. `heading` false keeps the
	 * title out of the heading outline for a card whose view already has its own.
	 */
	let {
		manifest,
		title,
		status,
		heading = true,
		compact = false
	}: {
		manifest: { id: string; category?: string; name: string };
		title: string;
		status: CardStatus;
		heading?: boolean;
		/** One-row cells have no room for a header: only the dot, in the corner. */
		compact?: boolean;
	} = $props();
	const statusText = $derived($t(`card.status.${status}`));
</script>

<header class="card-header" class:compact data-testid="card-header">
	{#if !compact}
		<ServiceLogo {manifest} size={22} />
		{#if heading}
			<h3 class="title" {title}>{title}</h3>
		{:else}
			<span class="title" {title}>{title}</span>
		{/if}
	{/if}
	<span
		class="dot"
		data-status={status}
		data-testid="card-status"
		role="img"
		aria-label={statusText}
		title={statusText}
	></span>
</header>

<style>
	:where(.card-header) {
		display: flex;
		flex-shrink: 0;
		align-items: center;
		gap: 0.5rem;
		min-width: 0;
	}
	:where(.card-header.compact) {
		position: absolute;
		top: 0.25rem;
		right: 0.25rem;
	}
	:where(.card-header .title) {
		flex: 1;
		min-width: 0;
		margin: 0;
		overflow: hidden;
		font-size: var(--text-md);
		font-weight: var(--weight-title);
		/* Up to two lines, so a long card name such as "Upcoming (Sonarr,
		   Radarr, Lidarr)" is not cut in a card two units wide. */
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow-wrap: anywhere;
	}
	:where(.card-header .dot) {
		flex: none;
		box-sizing: border-box;
		width: 0.5rem;
		height: 0.5rem;
		border-radius: 50%;
		background: var(--muted);
	}
	:where(.card-header .dot[data-status='ok']) {
		background: var(--ok);
	}
	:where(.card-header .dot[data-status='error']) {
		background: var(--danger);
	}
	/* Not only a colour: an older value is a ring, a first load a dashed one. */
	:where(.card-header .dot[data-status='stale']) {
		border: 2px solid var(--muted);
		background: transparent;
	}
	:where(.card-header .dot[data-status='loading']) {
		border: 1px dashed var(--muted);
		background: transparent;
	}
</style>
