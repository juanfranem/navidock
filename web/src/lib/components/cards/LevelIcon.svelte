<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import { levelKey, type Level } from '#lib/integrations/views.js';

	/**
	 * A `list` item level (ADR 0024): one shape per level, so it is not told by
	 * colour alone, and the translated name as its label.
	 */
	let { level, size = '0.875rem' }: { level: Level; size?: string } = $props();
</script>

<span
	class="level {level}"
	role="img"
	aria-label={$t(levelKey(level))}
	title={$t(levelKey(level))}
	data-level={level}
>
	<svg
		viewBox="0 0 24 24"
		width={size}
		height={size}
		aria-hidden="true"
		fill="none"
		stroke="currentColor"
		stroke-width="2.25"
		stroke-linecap="round"
		stroke-linejoin="round"
	>
		{#if level === 'info'}
			<circle cx="12" cy="12" r="9" />
			<path d="M12 11v6M12 7.5v.01" />
		{:else if level === 'warning'}
			<path d="M12 3 2 20h20z" />
			<path d="M12 10v4M12 17.5v.01" />
		{:else}
			<circle cx="12" cy="12" r="9" />
			<path d="m9 9 6 6M15 9l-6 6" />
		{/if}
	</svg>
</span>

<style>
	.level {
		display: inline-flex;
		flex-shrink: 0;
		line-height: 0;
		color: var(--muted);
	}
	.warning {
		color: #d97706;
	}
	.error {
		color: var(--danger);
	}
</style>
