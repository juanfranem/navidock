<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import type { NoteOptions } from '#lib/config/types.js';
	import { validateNote } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { NoteValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: NoteValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: NoteValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let title = $state(value.options.title ?? '');
	// svelte-ignore state_referenced_locally
	let text = $state(value.options.text);
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	let touched = $state(false);

	const options = $derived<NoteOptions>({
		...(title.trim() ? { title: title.trim() } : {}),
		text
	});
	const problems = $derived(validateNote(options));

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'note', options, w, h, variant: 'compact' });
		return true;
	}
</script>

{#snippet error(field: 'title' | 'text')}
	{#if touched && problems[field]}
		<span class="error" id="err-{field}">{$t(problemKey(problems[field]))}</span>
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
		{$t('form.noteText')}
		<textarea
			bind:value={text}
			rows="6"
			maxlength="4000"
			aria-invalid={touched && !!problems.text}
			aria-describedby="err-text"></textarea>
	</label>
	{@render error('text')}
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
