<script lang="ts">
	import type { Snippet } from 'svelte';

	/**
	 * The empty and error states every integration card shares (M22i): a glyph
	 * and one line. The error keeps its `role="status"` and clamps in short
	 * cells (`lines`), with the whole text as a tooltip.
	 */
	let {
		kind,
		lines,
		title,
		testid,
		children
	}: {
		kind: 'empty' | 'error';
		/** Clamp the line to this many text lines (short cells). */
		lines?: number;
		title?: string;
		testid?: string;
		children: Snippet;
	} = $props();
	// Lucide "inbox" and "circle-alert" (ISC, credited in docs/about/licenses.md).
	const GLYPH = {
		empty:
			'M22 12h-6l-2 3h-4l-2-3H2M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z',
		error: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zM12 8v4M12 16h.01'
	} as const;
</script>

<p
	class="state {kind}"
	class:compact={lines !== undefined}
	style:--lines={lines}
	role={kind === 'error' ? 'status' : undefined}
	{title}
	data-testid={testid}
>
	<svg
		class="glyph"
		viewBox="0 0 24 24"
		width="16"
		height="16"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
		stroke-linecap="round"
		stroke-linejoin="round"
		aria-hidden="true"
	>
		<path d={GLYPH[kind]} />
	</svg>
	<span class="line">{@render children()}</span>
</p>

<style>
	:where(.state) {
		display: flex;
		flex-shrink: 0;
		align-items: flex-start;
		gap: 0.375rem;
		margin: 0;
		font-size: var(--text-sm);
		overflow-wrap: anywhere;
	}
	:where(.state.empty) {
		color: var(--muted);
		font-size: 0.875rem;
	}
	:where(.state.error) {
		color: var(--danger);
	}
	:where(.state .glyph) {
		flex: none;
		margin-top: 0.125rem;
	}
	:where(.state .line) {
		min-width: 0;
	}
	/* One-row cells are short: smaller text, clamped, without the glyph. */
	:where(.state.compact) {
		font-size: 0.75rem;
		line-height: 1.2;
	}
	:where(.state.compact .glyph) {
		display: none;
	}
	:where(.state.compact .line) {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: var(--lines);
		line-clamp: var(--lines);
	}
</style>
