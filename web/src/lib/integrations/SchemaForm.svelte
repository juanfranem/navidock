<script lang="ts">
	import type { Field, Manifest } from '#lib/api/integrations.js';
	import { problemKey } from '#lib/config/errors.js';
	import type { Problem } from '#lib/config/types.js';
	import { tick } from 'svelte';
	import { locale, t } from '#lib/i18n/index.js';
	import ConnectionField from './ConnectionField.svelte';
	import MunicipalityField from './MunicipalityField.svelte';
	import { integrationText } from './text.js';

	/**
	 * One control per field of a card type (ADR 0015). `values` is edited in
	 * place; lists are arrays of rows. Problems use the server's paths
	 * (`options.<key>` and `options.<key>[n]`) and show once `touched`.
	 */
	let {
		fields,
		manifest,
		values = $bindable(),
		problems,
		touched
	}: {
		fields: Field[];
		manifest: Manifest;
		values: Record<string, unknown>;
		problems: Problem[];
		touched: boolean;
	} = $props();

	const text = (key: string) => integrationText(manifest, key, $locale);
	const codeAt = (path: string) => problems.find((p) => p.path === path)?.code;
	const uid = `sf-${Math.random().toString(36).slice(2)}`;

	function rows(key: string): string[] {
		const v = values[key];
		return Array.isArray(v) ? (v as string[]) : [];
	}
	let form: HTMLElement;

	/** Focuses row `i` of a list field, or its Add button when there is no such row. */
	async function focusRow(key: string, i: number) {
		await tick();
		const group = form.querySelector(`[data-list="${CSS.escape(key)}"]`);
		const inputs = group?.querySelectorAll<HTMLInputElement>('.list-row input');
		(inputs?.[i] ?? group?.querySelector<HTMLElement>('.add-row'))?.focus();
	}
	function addRow(key: string) {
		values[key] = [...rows(key), ''];
		void focusRow(key, rows(key).length - 1);
	}
	function removeRow(key: string, i: number) {
		values[key] = rows(key).filter((_, j) => j !== i);
		void focusRow(key, i > 0 ? i - 1 : 0);
	}

	/** Result of the last file import, per list field (M7f). */
	let imported = $state<Record<string, string>>({});
	const pickers: Record<string, HTMLInputElement> = {};

	/** Fills a list from a Takeout subscriptions.csv read in the browser. */
	async function importFile(f: Field, input: HTMLInputElement) {
		const file = input.files?.[0];
		input.value = '';
		if (!file) return;
		try {
			const { mergeChannels, readTakeout } = await import('./takeout.js');
			const { ids, skipped } = await readTakeout(file);
			const max = f.maxItems ?? 0;
			const m = mergeChannels(rows(f.key), ids, max);
			values[f.key] = m.rows;
			const parts = [$t('form.takeout.added', { n: m.added })];
			if (m.duplicates) parts.push($t('form.takeout.duplicates', { n: m.duplicates }));
			if (skipped) parts.push($t('form.takeout.skipped', { n: skipped }));
			if (m.overflow) parts.push($t('form.takeout.overflow', { n: m.overflow, max }));
			imported[f.key] = parts.join(' ');
		} catch (e) {
			const code = e instanceof Error ? e.message : '';
			imported[f.key] = $t(
				code === 'too_large'
					? 'form.takeout.tooLarge'
					: code === 'no_ids'
						? 'form.takeout.noIds'
						: 'form.takeout.unreadable'
			);
		}
	}
</script>

{#snippet error(path: string, id: string)}
	{@const code = touched ? codeAt(path) : undefined}
	{#if code}
		<span class="error" {id}>{$t(problemKey(code))}</span>
	{/if}
{/snippet}

<div class="schema-form" bind:this={form}>
	{#each fields as f (f.key)}
		{@const path = `options.${f.key}`}
		{@const id = `${uid}-${f.key}`}
		{@const invalid = touched && !!codeAt(path)}
		{@const describedBy = `${id}-err${f.helpKey ? ` ${id}-help` : ''}`}
		{#if f.type === 'boolean'}
			<label class="check">
				<input
					type="checkbox"
					checked={values[f.key] === true}
					onchange={(e) => (values[f.key] = e.currentTarget.checked)}
					aria-invalid={invalid}
					aria-describedby={describedBy}
				/>
				{text(f.labelKey)}
			</label>
			{#if f.helpKey}<p class="hint" id="{id}-help">{text(f.helpKey)}</p>{/if}
			{@render error(path, `${id}-err`)}
		{:else if f.type === 'list'}
			<fieldset class="list" aria-describedby={describedBy} data-list={f.key}>
				<legend>{text(f.labelKey)}</legend>
				{#if f.helpKey}<p class="hint" id="{id}-help">{text(f.helpKey)}</p>{/if}
				{#each rows(f.key) as row, i (i)}
					{@const rowPath = `${path}[${i}]`}
					<div class="list-row">
						<input
							value={row}
							oninput={(e) => {
								const next = [...rows(f.key)];
								next[i] = e.currentTarget.value;
								values[f.key] = next;
							}}
							type={f.items === 'url' ? 'url' : 'text'}
							inputmode={f.items === 'url' ? 'url' : undefined}
							placeholder={f.items === 'url' ? 'https://' : undefined}
							maxlength={f.items === 'text' ? (f.maxLength ?? 200) : undefined}
							aria-label={$t('form.item', { n: i + 1 })}
							aria-invalid={touched && !!codeAt(rowPath)}
							aria-describedby="{id}-err{i}"
						/>
						<button
							type="button"
							class="remove"
							aria-label={$t('form.removeItem', { n: i + 1 })}
							onclick={() => removeRow(f.key, i)}
						>
							×
						</button>
					</div>
					{@render error(rowPath, `${id}-err${i}`)}
				{/each}
				<button
					type="button"
					class="add-row"
					disabled={rows(f.key).length >= (f.maxItems ?? 0)}
					onclick={() => addRow(f.key)}
				>
					+ {$t('form.addItem')}
				</button>
				{#if f.items === 'text' && f.import === 'youtube-takeout'}
					<div class="import">
						<button
							type="button"
							aria-describedby="{id}-import-help"
							onclick={() => pickers[f.key]?.click()}
						>
							{$t('form.takeout.import')}
						</button>
						<input
							type="file"
							accept=".csv,text/csv"
							hidden
							tabindex="-1"
							aria-label={$t('form.takeout.import')}
							bind:this={pickers[f.key]}
							onchange={(e) => importFile(f, e.currentTarget)}
						/>
						<p class="hint" id="{id}-import-help">{$t('form.takeout.hint')}</p>
						<p class="import-status" role="status">{imported[f.key] ?? ''}</p>
					</div>
				{/if}
			</fieldset>
			{@render error(path, `${id}-err`)}
		{:else if f.type === 'connection'}
			<ConnectionField
				label={text(f.labelKey)}
				integration={f.integration ?? manifest.id}
				required={f.required === true}
				bind:value={values[f.key]}
				{invalid}
				{describedBy}
			/>
			{#if f.helpKey}<p class="hint" id="{id}-help">{text(f.helpKey)}</p>{/if}
			{@render error(path, `${id}-err`)}
		{:else if f.type === 'text' && f.search === 'aemet-municipality'}
			<MunicipalityField
				label={text(f.labelKey)}
				bind:value={values[f.key]}
				{invalid}
				{describedBy}
			/>
			{#if f.helpKey}<p class="hint" id="{id}-help">{text(f.helpKey)}</p>{/if}
			{@render error(path, `${id}-err`)}
		{:else}
			<label>
				{text(f.labelKey)}
				{#if f.type === 'select'}
					<select
						value={values[f.key] ?? ''}
						onchange={(e) => (values[f.key] = e.currentTarget.value)}
						aria-invalid={invalid}
						aria-describedby={describedBy}
					>
						{#if !f.required || values[f.key] === undefined}<option value=""></option>{/if}
						{#each f.choices ?? [] as c (c.value)}
							<option value={c.value}>{text(c.labelKey)}</option>
						{/each}
					</select>
				{:else if f.type === 'number'}
					<input
						type="number"
						step="1"
						min={f.min}
						max={f.max}
						value={values[f.key] ?? ''}
						oninput={(e) =>
							(values[f.key] =
								e.currentTarget.value === '' ? undefined : e.currentTarget.valueAsNumber)}
						aria-invalid={invalid}
						aria-describedby={describedBy}
					/>
				{:else}
					<input
						type={f.type === 'url' ? 'url' : 'text'}
						inputmode={f.type === 'url' ? 'url' : undefined}
						placeholder={f.type === 'url' ? 'https://' : undefined}
						maxlength={f.type === 'text' ? (f.maxLength ?? 200) : undefined}
						value={values[f.key] ?? ''}
						oninput={(e) => (values[f.key] = e.currentTarget.value)}
						aria-invalid={invalid}
						aria-describedby={describedBy}
					/>
				{/if}
			</label>
			{#if f.helpKey}<p class="hint" id="{id}-help">{text(f.helpKey)}</p>{/if}
			{@render error(path, `${id}-err`)}
		{/if}
	{/each}
</div>

<style>
	fieldset {
		margin: 0 0 0.75rem;
		padding: 0;
		border: 0;
		font-size: 0.875rem;
	}
	legend {
		margin-bottom: 0.25rem;
		padding: 0;
	}
	.hint {
		margin: -0.25rem 0 0.75rem;
	}
	fieldset .hint {
		margin: 0 0 0.5rem;
	}
	.list-row {
		display: flex;
		gap: 0.375rem;
		margin-bottom: 0.5rem;
	}
	.list-row input {
		flex: 1;
		min-width: 0;
	}
	.list-row + :global(.error) {
		margin-top: -0.25rem;
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.import {
		margin-top: 0.75rem;
	}
	.import .hint {
		margin: 0.25rem 0 0;
	}
	.import-status {
		margin: 0.25rem 0 0;
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
</style>
