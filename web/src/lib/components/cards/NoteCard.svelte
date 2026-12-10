<script lang="ts">
	import type { NoteOptions } from '#lib/config/types.js';

	let { options }: { options: NoteOptions } = $props();
</script>

<!-- The text is user input shown to every viewer: only ever text, never HTML. -->
<div class="card card-face note" data-testid="note">
	{#if options.title}<strong class="title" title={options.title}>{options.title}</strong>{/if}
	<!-- A long note scrolls, so the keyboard must reach it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<p class="text" tabindex="0" data-testid="note-text">{options.text}</p>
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
	.text {
		flex: 1;
		min-height: 0;
		margin: 0;
		overflow-y: auto;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
		font-size: 0.875rem;
	}
</style>
