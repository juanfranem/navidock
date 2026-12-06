<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { validateSection } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { SectionValue } from './types.js';

	let {
		value,
		isNew,
		onapply,
		onclose,
		ondelete
	}: {
		value: SectionValue;
		isNew: boolean;
		onapply: (v: SectionValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let title = $state(value.title);
	// svelte-ignore state_referenced_locally
	let span = $state(value.span);
	// svelte-ignore state_referenced_locally
	let layout = $state(value.layout);
	let touched = $state(false);
	const problems = $derived(validateSection({ title }));

	function apply(): boolean {
		touched = true;
		if (problems.title) return false;
		onapply({ title: title.trim(), span, layout });
		return true;
	}
</script>

<FormDialog
	title={$t(isNew ? 'edit.newSection' : 'edit.editSectionTitle')}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteSection')}
>
	<label>
		{$t('form.title')}
		<input
			bind:value={title}
			maxlength="200"
			aria-invalid={touched && !!problems.title}
			aria-describedby="err-title"
		/>
	</label>
	{#if touched && problems.title}
		<span class="error" id="err-title">{$t(problemKey(problems.title))}</span>
	{/if}
	<label>
		{$t('form.span')}
		<select bind:value={span}>
			{#each [1, 2, 3, 4] as n (n)}<option value={n}>{n}</option>{/each}
		</select>
	</label>
	<label>
		{$t('form.layout')}
		<select bind:value={layout}>
			<option value="grid">{$t('form.layout.grid')}</option>
			<option value="list">{$t('form.layout.list')}</option>
		</select>
	</label>
</FormDialog>
