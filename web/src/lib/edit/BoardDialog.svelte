<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { slugify } from '#lib/config/ids.js';
	import { validateBoard } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { BoardValue } from './types.js';

	let {
		value,
		isNew,
		otherSlugs,
		onapply,
		onclose,
		ondelete
	}: {
		value: BoardValue;
		isNew: boolean;
		/** Slugs of every other board, for uniqueness. */
		otherSlugs: string[];
		onapply: (v: BoardValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// svelte-ignore state_referenced_locally
	let title = $state(value.title);
	// svelte-ignore state_referenced_locally
	let slug = $state(value.slug);
	// A new board's slug follows its title until the user edits the slug.
	// svelte-ignore state_referenced_locally
	let slugEdited = $state(!isNew);
	let touched = $state(false);

	const problems = $derived(validateBoard({ title, slug }, otherSlugs));

	function onTitle() {
		if (!slugEdited) slug = slugify(title, otherSlugs);
	}

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ title: title.trim(), slug });
		return true;
	}
</script>

<FormDialog
	title={$t(isNew ? 'edit.newBoard' : 'edit.editBoard')}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteBoard')}
>
	<label>
		{$t('form.title')}
		<input
			bind:value={title}
			oninput={onTitle}
			maxlength="200"
			aria-invalid={touched && !!problems.title}
			aria-describedby="err-title"
		/>
	</label>
	{#if touched && problems.title}
		<span class="error" id="err-title">{$t(problemKey(problems.title))}</span>
	{/if}
	<label>
		{$t('form.slug')}
		<input
			bind:value={slug}
			oninput={() => (slugEdited = true)}
			maxlength="40"
			autocapitalize="off"
			spellcheck="false"
			aria-invalid={touched && !!problems.slug}
			aria-describedby="err-slug hint-slug"
		/>
		<span class="hint" id="hint-slug">{$t('form.slugHint', { slug: slug || '…' })}</span>
	</label>
	{#if touched && problems.slug}
		<span class="error" id="err-slug">{$t(problemKey(problems.slug))}</span>
	{/if}
</FormDialog>
