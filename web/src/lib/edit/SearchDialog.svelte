<script lang="ts">
	import { problemKey } from '#lib/config/errors.js';
	import { SEARCH_ENGINES, SEARCH_ENGINE_NAMES } from '#lib/config/searchEngines.js';
	import type { SearchEngineId } from '#lib/config/searchEngines.js';
	import type { SearchOptions } from '#lib/config/types.js';
	import { validateSearch } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { SearchValue } from './types.js';

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: SearchValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: SearchValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let engine = $state<SearchEngineId | 'custom'>(value.options.engine ?? 'duckduckgo');
	// svelte-ignore state_referenced_locally
	let url = $state(value.options.url ?? '');
	// svelte-ignore state_referenced_locally
	let newTab = $state(value.options.newTab ?? true);
	// svelte-ignore state_referenced_locally
	let placeholder = $state(value.options.placeholder ?? '');
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	let touched = $state(false);

	/** Defaults stay out of the file, as the server's canonical form does. */
	const options = $derived<SearchOptions>({
		...(engine !== 'duckduckgo' ? { engine } : {}),
		...(engine === 'custom' ? { url: url.trim() } : {}),
		...(newTab ? {} : { newTab: false }),
		...(placeholder.trim() ? { placeholder: placeholder.trim() } : {})
	});
	const problems = $derived(validateSearch(options));

	function reason(field: string, code: string): string {
		return field === 'url' && code === 'invalid_url'
			? $t('form.searchUrlInvalid')
			: $t(problemKey(code));
	}

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'search', options, w, h, variant: 'compact' });
		return true;
	}
</script>

{#snippet error(field: 'url' | 'placeholder')}
	{#if touched && problems[field]}
		<span class="error" id="err-{field}">{reason(field, problems[field])}</span>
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
		{$t('form.searchEngine')}
		<select bind:value={engine} data-testid="search-engine">
			{#each Object.keys(SEARCH_ENGINES) as id (id)}
				<option value={id}>{SEARCH_ENGINE_NAMES[id as SearchEngineId]}</option>
			{/each}
			<option value="custom">{$t('form.searchCustom')}</option>
		</select>
	</label>
	{#if engine === 'custom'}
		<label>
			{$t('form.searchUrl')}
			<input
				bind:value={url}
				maxlength="600"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				placeholder="https://example.com/search?q=%s"
				aria-invalid={touched && !!problems.url}
				aria-describedby="search-url-hint err-url"
				data-testid="search-url"
			/>
		</label>
		<p class="hint" id="search-url-hint">{$t('form.searchUrlHint')}</p>
		{@render error('url')}
	{/if}
	<label>
		{$t('form.searchPlaceholder')}
		<input
			bind:value={placeholder}
			maxlength="120"
			aria-invalid={touched && !!problems.placeholder}
			aria-describedby="err-placeholder"
		/>
	</label>
	{@render error('placeholder')}
	<label class="check">
		<input type="checkbox" bind:checked={newTab} />
		{$t('form.newTab')}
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
