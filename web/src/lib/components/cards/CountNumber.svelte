<script lang="ts">
	import { locale } from '#lib/i18n/index.js';
	import { formatCount } from '#lib/integrations/counts.js';
	import { NumberTween } from '#lib/motion/tweened.svelte.js';

	/**
	 * A `counts` number in the UI locale. A big one is shown compact ("1.2M")
	 * with the full number for screen readers and as a tooltip.
	 */
	let { value }: { value: number } = $props();
	// While the number glides, the shown text is a stand-in; the accessible text
	// is always the final value (ADR 0086).
	// The first value is shown as is, so reading the prop once is intended.
	// svelte-ignore state_referenced_locally
	const tween = new NumberTween(value);
	$effect(() => tween.to(value));
	const moving = $derived(Math.round(tween.value) !== value);
	const n = $derived(formatCount(value, $locale));
	const shown = $derived(formatCount(Math.round(tween.value), $locale).short);
</script>

{#if moving}<span class="number" title={n.full}>
		<span aria-hidden="true">{shown}</span><span class="sr-only">{n.full}</span>
	</span>{:else if n.short === n.full}{n.full}{:else}<span class="number" title={n.full}>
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
