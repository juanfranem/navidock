<script lang="ts">
	import { tick } from 'svelte';
	import { t } from '#lib/i18n/index.js';
	import {
		DEFAULT_LIMITS,
		sizeAllowed,
		sizeFromKey,
		sizeLabel,
		type SizeLimits
	} from './sizePicker.js';

	/**
	 * Width × height of a card, picked on a 4×4 grid (M22j): click a cell or use
	 * the arrow keys. Sizes the card type does not allow are disabled.
	 */
	let {
		w = $bindable(),
		h = $bindable(),
		limits = DEFAULT_LIMITS
	}: { w: number; h: number; limits?: SizeLimits } = $props();

	const labelId = `size-${Math.random().toString(36).slice(2)}`;
	const rows = [1, 2, 3, 4];
	let group: HTMLElement;

	function pick(nw: number, nh: number) {
		w = nw;
		h = nh;
	}

	async function onkeydown(e: KeyboardEvent) {
		const next = sizeFromKey({ w, h }, e.key, limits);
		if (!next) return;
		e.preventDefault();
		pick(next.w, next.h);
		await tick();
		group.querySelector<HTMLElement>('[aria-checked="true"]')?.focus();
	}
</script>

<div class="size">
	<span class="caption" id={labelId}>{$t('form.size')}</span>
	<!-- svelte-ignore a11y_interactive_supports_focus -->
	<div
		class="grid"
		role="radiogroup"
		aria-labelledby={labelId}
		bind:this={group}
		{onkeydown}
		tabindex="-1"
	>
		{#each rows as r (r)}
			{#each rows as c (c)}
				{@const on = c === w && r === h}
				<button
					type="button"
					role="radio"
					class:within={c <= w && r <= h}
					aria-checked={on}
					aria-label={sizeLabel(c, r)}
					tabindex={on ? 0 : -1}
					disabled={!sizeAllowed(c, r, limits)}
					onclick={() => pick(c, r)}
				></button>
			{/each}
		{/each}
	</div>
	<output class="value" aria-live="polite">{sizeLabel(w, h)}</output>
</div>

<style>
	.size {
		display: grid;
		gap: 0.25rem;
		margin-bottom: 0.75rem;
		font-size: 0.875rem;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(4, 2rem);
		gap: 0.25rem;
		width: max-content;
	}
	.grid:focus {
		outline: none;
	}
	button {
		width: 2rem;
		height: 2rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		cursor: pointer;
		transition: background var(--motion-fast) var(--ease-out);
	}
	button.within {
		background: color-mix(in srgb, var(--btn-bg) 35%, var(--card-bg));
	}
	button[aria-checked='true'] {
		border-color: var(--btn-border);
		background: var(--btn-bg);
	}
	button:disabled {
		opacity: 0.35;
		cursor: not-allowed;
	}
	.value {
		color: var(--muted);
	}
</style>
