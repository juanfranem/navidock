<script lang="ts">
	import { locale } from '#lib/i18n/index.js';
	import { formatCount } from '#lib/integrations/counts.js';

	/**
	 * A `counts` number in the UI locale. A big one is shown compact ("1.2M")
	 * with the full number for screen readers and as a tooltip.
	 */
	let { value }: { value: number } = $props();
	const n = $derived(formatCount(value, $locale));
</script>

{#if n.short === n.full}{n.full}{:else}<span class="number" title={n.full}>
		<span aria-hidden="true">{n.short}</span><span class="sr-only">{n.full}</span>
	</span>{/if}

<style>
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
