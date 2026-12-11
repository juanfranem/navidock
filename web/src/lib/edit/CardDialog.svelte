<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import type { LinkOptions } from '#lib/config/types.js';
	import { validateLink } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import CardPreview from './CardPreview.svelte';
	import FormDialog from './FormDialog.svelte';
	import type { LinkValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: LinkValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: LinkValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let label = $state(value.options.label);
	// svelte-ignore state_referenced_locally
	let url = $state(value.options.url);
	// svelte-ignore state_referenced_locally
	let icon = $state(value.options.icon ?? '');
	// svelte-ignore state_referenced_locally
	let newTab = $state(value.options.newTab ?? false);
	// svelte-ignore state_referenced_locally
	let status = $state(value.options.status ?? false);
	// svelte-ignore state_referenced_locally
	let insecureTls = $state(value.options.insecureTls ?? false);
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	// svelte-ignore state_referenced_locally
	let variant = $state(value.variant);
	let touched = $state(false);

	const options = $derived<LinkOptions>({
		label,
		url: url.trim(),
		...(icon.trim() ? { icon: icon.trim() } : {}),
		...(newTab ? { newTab } : {}),
		...(status ? { status } : {}),
		...(status && insecureTls ? { insecureTls } : {})
	});
	const problems = $derived(validateLink(options));

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'link', options, w, h, variant });
		return true;
	}
</script>

{#snippet preview()}
	<CardPreview type="link" {w} {h} {variant} {options} layout={inList ? 'list' : 'grid'} />
{/snippet}

{#snippet error(field: 'label' | 'url' | 'icon')}
	{#if touched && problems[field]}
		<span class="error" id="err-{field}">{$t(problemKey(problems[field]))}</span>
	{/if}
{/snippet}

<FormDialog
	variant="panel"
	{preview}
	title={$t(isNew ? 'edit.newCard' : 'edit.editCard')}
	onapply={apply}
	{onclose}
	{ondelete}
	deleteLabel={$t('edit.deleteCard')}
>
	<label>
		{$t('form.label')}
		<input
			bind:value={label}
			maxlength="200"
			aria-invalid={touched && !!problems.label}
			aria-describedby="err-label"
		/>
	</label>
	{@render error('label')}
	<label>
		{$t('form.url')}
		<input
			bind:value={url}
			type="url"
			inputmode="url"
			placeholder="http://"
			aria-invalid={touched && !!problems.url}
			aria-describedby="err-url"
		/>
	</label>
	{@render error('url')}
	<label>
		{$t('form.icon')}
		<input
			bind:value={icon}
			aria-invalid={touched && !!problems.icon}
			aria-describedby="err-icon"
		/>
	</label>
	{@render error('icon')}
	<label class="check">
		<input type="checkbox" bind:checked={newTab} />
		{$t('form.newTab')}
	</label>
	<label class="check">
		<input type="checkbox" bind:checked={status} />
		{$t('form.status')}
	</label>
	{#if status}
		<label class="check">
			<input type="checkbox" bind:checked={insecureTls} aria-describedby="tls-warning" />
			{$t('form.insecureTls')}
		</label>
		{#if insecureTls}
			<p class="hint warning" id="tls-warning">{$t('form.insecureTlsWarning')}</p>
		{/if}
	{/if}
	<label>
		{$t('form.variant')}
		<select bind:value={variant}>
			<option value="compact">{$t('form.variant.compact')}</option>
			<option value="tile">{$t('form.variant.tile')}</option>
		</select>
	</label>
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
