<script lang="ts">
	import { iconKind } from '#lib/config/links.js';
	import { editMode } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import type { LinkOptions } from '#lib/config/types.js';

	/** Icon + label of a link card; shared by the view and edit mode. */
	let { options }: { options: LinkOptions } = $props();

	/** The icon URL that failed to load; a new URL gets a fresh try. */
	let failedSrc = $state<string>();
	/**
	 * The dashboard setting; while editing, the draft's (a live preview). The
	 * page's CSP may block remote images until a reload (ADR 0011), so they
	 * are not tried then either.
	 */
	const blockRemote = $derived(
		(editMode.editor?.draft ?? configState.doc)?.settings?.blockRemoteIcons === true ||
			!configState.remoteImagesAllowed
	);
	const kind = $derived(
		failedSrc === options.icon ? 'letter' : iconKind(options.icon, blockRemote)
	);
	const letter = $derived(options.label.trim().charAt(0).toUpperCase());
</script>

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

<style>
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
	/* Narrow cells: smaller icon and label (the card stacks them). */
	@container (max-width: 8rem) {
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
