<script lang="ts">
	import { isTimeZone } from '#lib/components/cards/clock.js';
	import { problemKey } from '#lib/config/errors.js';
	import type { CountdownOptions } from '#lib/config/types.js';
	import { validateCountdown } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { CountdownValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: CountdownValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: CountdownValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let title = $state(value.options.title ?? '');
	// svelte-ignore state_referenced_locally
	let target = $state(value.options.target ?? '');
	// svelte-ignore state_referenced_locally
	let timeZone = $state(value.options.timeZone ?? '');
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	let touched = $state(false);

	// Names the browser knows, as suggestions where it can list them.
	const zones: string[] =
		typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];

	const options = $derived<CountdownOptions>({
		...(title.trim() ? { title: title.trim() } : {}),
		target,
		...(timeZone.trim() ? { timeZone: timeZone.trim() } : {})
	});
	const problems = $derived(validateCountdown(options, isTimeZone));

	function reason(code: string): string {
		return code === 'unknown_time_zone' ? $t('form.timeZoneUnknown') : $t(problemKey(code));
	}

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'countdown', options, w, h, variant: 'compact' });
		return true;
	}
</script>

{#snippet error(field: 'title' | 'target' | 'timeZone')}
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
	<label>
		{$t('form.title')}
		<input
			bind:value={title}
			maxlength="120"
			aria-invalid={touched && !!problems.title}
			aria-describedby="err-title"
		/>
	</label>
	{@render error('title')}
	<label>
		{$t('form.countdownTarget')}
		<input
			type="datetime-local"
			bind:value={target}
			aria-invalid={touched && !!problems.target}
			aria-describedby="target-hint err-target"
		/>
	</label>
	<p class="hint" id="target-hint">{$t('form.countdownTargetHint')}</p>
	{@render error('target')}
	<label>
		{$t('form.timeZone')}
		<input
			bind:value={timeZone}
			list="countdown-zones"
			autocomplete="off"
			autocapitalize="off"
			spellcheck="false"
			placeholder="Europe/Madrid"
			aria-invalid={touched && !!problems.timeZone}
			aria-describedby="err-timeZone"
		/>
	</label>
	<datalist id="countdown-zones">
		{#each zones as z (z)}<option value={z}></option>{/each}
	</datalist>
	{@render error('timeZone')}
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
