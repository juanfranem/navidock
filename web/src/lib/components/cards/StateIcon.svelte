<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import { stateKey, type State } from '#lib/integrations/views.js';

	/** A `progress` item state (ADR 0024) drawn inline; the label is the translated name. */
	let { state, size = '1rem' }: { state: State; size?: string } = $props();
</script>

<span class="state {state}" role="img" aria-label={$t(stateKey(state))} title={$t(stateKey(state))}>
	<svg
		viewBox="0 0 24 24"
		width={size}
		height={size}
		aria-hidden="true"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
		stroke-linecap="round"
		stroke-linejoin="round"
		data-state={state}
	>
		{#if state === 'active'}
			<path d="M7 4.5v15l12-7.5z" fill="currentColor" />
		{:else if state === 'paused'}
			<path d="M8 5v14M16 5v14" stroke-width="3" />
		{:else if state === 'queued'}
			<circle cx="12" cy="12" r="9" />
			<path d="M12 7v5l3 2" />
		{:else if state === 'warning'}
			<path d="M12 3 2 20h20z" />
			<path d="M12 10v4M12 17.5v.01" />
		{:else if state === 'error'}
			<circle cx="12" cy="12" r="9" />
			<path d="m9 9 6 6M15 9l-6 6" />
		{:else}
			<path d="m5 12.5 4.5 4.5L19 7.5" />
		{/if}
	</svg>
</span>

<style>
	.state {
		display: inline-flex;
		flex-shrink: 0;
		line-height: 0;
	}
	.active {
		color: var(--accent);
	}
	.paused,
	.queued {
		color: var(--muted);
	}
	.error {
		color: var(--danger);
	}
	.done {
		color: var(--ok);
	}
</style>
