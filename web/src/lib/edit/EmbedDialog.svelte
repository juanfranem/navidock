<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import type { EmbedOptions } from '#lib/config/types.js';
	import { validateEmbed } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { EmbedValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: EmbedValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: EmbedValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let title = $state(value.options.title ?? '');
	// svelte-ignore state_referenced_locally
	let url = $state(value.options.url ?? '');
	// svelte-ignore state_referenced_locally
	let isPublic = $state(value.options.public === true);
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	let touched = $state(false);

	const options = $derived<EmbedOptions>({
		...(title.trim() ? { title: title.trim() } : {}),
		url: url.trim(),
		...(isPublic ? { public: true } : {})
	});
	const problems = $derived(validateEmbed(options));

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'embed', options, w, h, variant: 'compact' });
		return true;
	}
</script>

{#snippet error(field: 'title' | 'url')}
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
		{$t('form.url')}
		<input
			type="url"
			bind:value={url}
			placeholder="https://grafana.lan:3000/d/abc"
			autocomplete="off"
			spellcheck="false"
			aria-invalid={touched && !!problems.url}
			aria-describedby="embed-hint err-url"
		/>
	</label>
	<p class="hint" id="embed-hint">{$t('form.embedUrlHint')}</p>
	{@render error('url')}
	<label class="check">
		<input type="checkbox" bind:checked={isPublic} />
		{$t('form.embedPublic')}
	</label>
	<p class="hint">{$t('form.embedPublicHint')}</p>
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
