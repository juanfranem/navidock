<script lang="ts">
	import { isTimeZone } from '#lib/components/cards/clock.js';
	import { problemKey } from '#lib/config/errors.js';
	import type { ClockOptions } from '#lib/config/types.js';
	import { validateClock } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { ClockValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: ClockValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: ClockValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let timeZone = $state(value.options.timeZone ?? '');
	// svelte-ignore state_referenced_locally
	let hour = $state<'auto' | '12' | '24'>(value.options.hour ?? 'auto');
	// svelte-ignore state_referenced_locally
	let showDate = $state(value.options.showDate ?? true);
	// svelte-ignore state_referenced_locally
	let showSeconds = $state(value.options.showSeconds ?? false);
	// svelte-ignore state_referenced_locally
	let label = $state(value.options.label ?? '');
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	// svelte-ignore state_referenced_locally
	let cities = $state(
		(value.options.zones ?? []).map((z) => ({ timeZone: z.timeZone, label: z.label ?? '' }))
	);
	let touched = $state(false);
	const MAX_CITIES = 6;

	// Names the browser knows, as suggestions where it can list them.
	const zones: string[] =
		typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];

	/** Defaults stay out of the file, as the server's canonical form does. */
	const options = $derived<ClockOptions>({
		...(cities.length === 0 && timeZone.trim() ? { timeZone: timeZone.trim() } : {}),
		...(cities.length > 0
			? {
					zones: cities.map((c) => ({
						timeZone: c.timeZone.trim(),
						...(c.label.trim() ? { label: c.label.trim() } : {})
					}))
				}
			: {}),
		...(hour !== 'auto' ? { hour } : {}),
		...(showDate ? {} : { showDate: false }),
		...(showSeconds ? { showSeconds: true } : {}),
		...(label.trim() ? { label: label.trim() } : {})
	});
	const problems = $derived(validateClock(options, isTimeZone));

	function reason(code: string): string {
		return code === 'unknown_time_zone' ? $t('form.timeZoneUnknown') : $t(problemKey(code));
	}

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'clock', options, w, h, variant: 'compact' });
		return true;
	}
</script>

{#snippet error(field: 'timeZone' | 'hour' | 'label')}
	{#if touched && problems[field]}
		<span class="error" id="err-{field}">{reason(problems[field])}</span>
	{/if}
{/snippet}

<FormDialog
	variant="panel"
	title={$t(isNew ? 'edit.newCard' : 'edit.editCard')}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteCard')}
>
	{#if cities.length === 0}
		<label>
			{$t('form.timeZone')}
			<input
				bind:value={timeZone}
				list="clock-zones"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				placeholder="Europe/Madrid"
				aria-invalid={touched && !!problems.timeZone}
				aria-describedby="zone-hint err-timeZone"
			/>
		</label>
		<p class="hint" id="zone-hint">{$t('form.timeZoneHint')}</p>
		{@render error('timeZone')}
	{/if}
	<datalist id="clock-zones">
		{#each zones as z (z)}<option value={z}></option>{/each}
	</datalist>
	<div class="cities" role="group" aria-label={$t('form.cities')}>
		{#each cities as city, i (i)}
			{@const n = i + 1}
			<fieldset data-city={i}>
				<legend>{$t('form.cityN', { n })}</legend>
				<label>
					{$t('form.timeZone')}
					<input
						bind:value={city.timeZone}
						list="clock-zones"
						autocomplete="off"
						autocapitalize="off"
						spellcheck="false"
						placeholder="Europe/Madrid"
						aria-invalid={touched && !!problems[`zones[${i}].timeZone`]}
					/>
				</label>
				{#if touched && problems[`zones[${i}].timeZone`]}
					<span class="error">{reason(problems[`zones[${i}].timeZone`])}</span>
				{/if}
				<label>
					{$t('form.label')}
					<input bind:value={city.label} maxlength="120" />
				</label>
				{#if touched && problems[`zones[${i}].label`]}
					<span class="error">{reason(problems[`zones[${i}].label`])}</span>
				{/if}
				<button
					type="button"
					data-action="remove-city"
					onclick={() => (cities = cities.filter((_, j) => j !== i))}
				>
					{$t('form.removeCity', { n })}
				</button>
			</fieldset>
		{/each}
	</div>
	<p class="add">
		<button
			type="button"
			data-action="add-city"
			disabled={cities.length >= MAX_CITIES}
			onclick={() => (cities = [...cities, { timeZone: '', label: '' }])}
		>
			{$t('form.addCity')}
		</button>
		{#if cities.length >= MAX_CITIES}
			<span class="hint" role="status">{$t('form.maxCities', { max: MAX_CITIES })}</span>
		{:else if cities.length > 0}
			<span class="hint">{$t('form.citiesHint')}</span>
		{/if}
	</p>
	<label>
		{$t('form.hour')}
		<select bind:value={hour}>
			<option value="auto">{$t('form.hour.auto')}</option>
			<option value="12">{$t('form.hour.12')}</option>
			<option value="24">{$t('form.hour.24')}</option>
		</select>
	</label>
	<label class="check">
		<input type="checkbox" bind:checked={showDate} />
		{$t('form.showDate')}
	</label>
	<label class="check">
		<input type="checkbox" bind:checked={showSeconds} />
		{$t('form.showSeconds')}
	</label>
	<label>
		{$t('form.label')}
		<input
			bind:value={label}
			maxlength="120"
			aria-invalid={touched && !!problems.label}
			aria-describedby="err-label"
		/>
	</label>
	{@render error('label')}
	{#if !inList}
		<div class="row">
			<label>
				{$t('form.w')}
				<select bind:value={w}>
					{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
				</select>
			</label>
			<label>
				{$t('form.h')}
				<select bind:value={h}>
					{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
				</select>
			</label>
		</div>
	{/if}
</FormDialog>

<style>
	.cities {
		display: grid;
		gap: 0.5rem;
		margin-bottom: 0.5rem;
	}
	fieldset {
		margin: 0;
		padding: 0.5rem 0.75rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
	}
	legend {
		padding: 0 0.25rem;
		font-size: 0.8125rem;
		color: var(--muted);
	}
	.add {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		margin: 0 0 0.75rem;
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		font-size: 0.875rem;
		cursor: pointer;
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
