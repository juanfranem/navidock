<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/i18n/index.js';
	import {
		label as optionLabel,
		loadMunicipalities,
		MUNICIPALITY_CODE,
		searchMunicipalities,
		type Municipality
	} from './municipalities.js';

	/**
	 * The municipality of an AEMET card (M13c): search by name in the list the
	 * server embeds (loaded when this form opens, never in the initial bundle).
	 * `value` is the 5-digit INE code, which can also be typed directly.
	 */
	let {
		label,
		value = $bindable(),
		invalid,
		describedBy,
		maxlength
	}: {
		label: string;
		value: unknown;
		invalid: boolean;
		describedBy: string;
		maxlength: number;
	} = $props();

	const uid = `mf-${Math.random().toString(36).slice(2)}`;
	let list = $state<Municipality[] | null>(null);
	let failed = $state(false);
	let query = $state(typeof value === 'string' ? value : '');
	let open = $state(false);
	let active = $state(0);

	const byCode = $derived(new Map((list ?? []).map((m) => [m.code, m])));
	const isCode = $derived(MUNICIPALITY_CODE.test(query));
	const options = $derived(
		list && open && query.trim() && !isCode ? searchMunicipalities(list, query) : []
	);
	const showEmpty = $derived(
		!!list && open && query.trim() !== '' && !isCode && options.length === 0
	);

	onMount(async () => {
		list = await loadMunicipalities();
		failed = list === null;
		// A saved card shows the name of its code, not the number.
		if (list && typeof value === 'string' && MUNICIPALITY_CODE.test(value)) {
			const m = byCode.get(value);
			if (m && query === value) query = optionLabel(m);
		}
	});

	function pick(m: Municipality) {
		value = m.code;
		query = optionLabel(m);
		open = false;
	}

	function onInput(text: string) {
		query = text;
		open = true;
		active = 0;
		// Only a code (picked or typed) is a value; a name being typed is not.
		value = MUNICIPALITY_CODE.test(text.trim()) ? text.trim() : '';
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			if (options.length === 0) return;
			e.preventDefault();
			const n = options.length;
			active = (active + (e.key === 'ArrowDown' ? 1 : n - 1)) % n;
		} else if (e.key === 'Enter' && open && options.length > 0) {
			e.preventDefault();
			pick(options[Math.min(active, options.length - 1)]);
		} else if (e.key === 'Escape' && open) {
			e.stopPropagation();
			open = false;
		}
	}
</script>

<div class="municipality">
	<label>
		{label}
		<input
			type="text"
			role="combobox"
			autocomplete="off"
			{maxlength}
			value={query}
			aria-autocomplete="list"
			aria-expanded={options.length > 0}
			aria-controls="{uid}-list"
			aria-activedescendant={options.length > 0 ? `${uid}-o${active}` : undefined}
			aria-invalid={invalid}
			aria-describedby={describedBy}
			oninput={(e) => onInput(e.currentTarget.value)}
			onfocus={() => (open = true)}
			onblur={() => (open = false)}
			onkeydown={onKeydown}
		/>
	</label>
	<ul id="{uid}-list" role="listbox" aria-label={label} hidden={options.length === 0}>
		{#each options as m, i (m.code)}
			<li
				id="{uid}-o{i}"
				role="option"
				aria-selected={i === active}
				class:active={i === active}
				onmousedown={(e) => {
					e.preventDefault();
					pick(m);
				}}
			>
				{optionLabel(m)} <span class="code">{m.code}</span>
			</li>
		{/each}
	</ul>
	<p class="status" role="status">
		{#if showEmpty}{$t('form.municipality.empty')}{:else if failed}{$t(
				'form.municipality.unavailable'
			)}{/if}
	</p>
</div>

<style>
	.municipality {
		position: relative;
	}
	.municipality .status {
		margin: 0;
		font-size: 0.8125rem;
		min-height: 0;
	}
	.municipality .status:empty {
		display: none;
	}
	ul {
		position: absolute;
		z-index: 5;
		left: 0;
		right: 0;
		margin: 0;
		padding: 0.25rem 0;
		list-style: none;
		max-height: 14rem;
		overflow: auto;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		font-size: 0.875rem;
	}
	ul[hidden] {
		display: none;
	}
	li {
		padding: 0.25rem 0.625rem;
		cursor: pointer;
	}
	li.active,
	li:hover {
		background: color-mix(in srgb, currentColor 12%, transparent);
	}
	.code {
		opacity: 0.6;
		font-size: 0.75rem;
	}
</style>
