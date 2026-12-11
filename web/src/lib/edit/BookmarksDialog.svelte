<script lang="ts">
	import { tick } from 'svelte';
	import { problemKey } from '#lib/config/errors.js';
	import type { BookmarksOptions } from '#lib/config/types.js';
	import { validateBookmarks } from '#lib/config/validate.js';
	import { t } from '#lib/i18n/index.js';
	import FormDialog from './FormDialog.svelte';
	import type { BookmarksValue } from './types.js';

	const MAX_LINKS = 20;

	let {
		value,
		isNew,
		inList = false,
		onapply,
		onclose,
		ondelete
	}: {
		value: BookmarksValue;
		isNew: boolean;
		/** The card is in a list section, where width and height have no effect. */
		inList?: boolean;
		onapply: (v: BookmarksValue) => void;
		onclose: () => void;
		ondelete?: () => void;
	} = $props();

	interface Row {
		/** Stable across moves, so each row keeps its inputs and focus. */
		key: number;
		label: string;
		url: string;
		icon: string;
	}

	let nextKey = 0;
	const newRow = (label = '', url = '', icon = ''): Row => ({ key: nextKey++, label, url, icon });

	// Editable copy; the draft changes only on "Apply".
	// svelte-ignore state_referenced_locally
	let title = $state(value.options.title ?? '');
	// svelte-ignore state_referenced_locally
	let rows = $state<Row[]>(
		value.options.links.length
			? value.options.links.map((l) => newRow(l.label, l.url, l.icon ?? ''))
			: [newRow()]
	);
	// svelte-ignore state_referenced_locally
	let w = $state(value.w);
	// svelte-ignore state_referenced_locally
	let h = $state(value.h);
	let touched = $state(false);
	let list: HTMLElement;

	const options = $derived<BookmarksOptions>({
		...(title.trim() ? { title: title.trim() } : {}),
		links: rows.map((r) => ({
			label: r.label,
			url: r.url.trim(),
			...(r.icon.trim() ? { icon: r.icon.trim() } : {})
		}))
	});
	const problems = $derived(validateBookmarks(options));
	const full = $derived(rows.length >= MAX_LINKS);

	function apply(): boolean {
		touched = true;
		if (Object.keys(problems).length > 0) return false;
		onapply({ type: 'bookmarks', options, w, h, variant: 'compact' });
		return true;
	}

	/** Focuses a row's button; a moved row's node may have lost focus. */
	async function focusButton(key: number, action: string) {
		await tick();
		const btn = list.querySelector<HTMLButtonElement>(
			`[data-row="${key}"] [data-action="${action}"]:not(:disabled)`
		);
		(
			btn ?? list.querySelector<HTMLButtonElement>(`[data-row="${key}"] button:not(:disabled)`)
		)?.focus();
	}

	async function add() {
		if (full) return;
		const row = newRow();
		rows.push(row);
		await tick();
		list.querySelector<HTMLInputElement>(`[data-row="${row.key}"] input`)?.focus();
	}

	async function remove(i: number) {
		rows.splice(i, 1);
		if (rows.length === 0) rows.push(newRow());
		// Keep focus in the list: the row that took the removed one's place,
		// or the last row when the last one was removed.
		const row = rows[Math.min(i, rows.length - 1)];
		await tick();
		list.querySelector<HTMLInputElement>(`[data-row="${row.key}"] input`)?.focus();
	}

	function move(i: number, by: -1 | 1) {
		const j = i + by;
		if (j < 0 || j >= rows.length) return;
		const key = rows[i].key;
		[rows[i], rows[j]] = [rows[j], rows[i]];
		void focusButton(key, by < 0 ? 'up' : 'down');
	}

	type Field = 'label' | 'url' | 'icon';
	const problemOf = (i: number, f: Field) => (touched ? problems[`links[${i}].${f}`] : undefined);
</script>

{#snippet error(id: string, code: string | undefined)}
	{#if code}<span class="error" {id}>{$t(problemKey(code))}</span>{/if}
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
	{@render error('err-title', touched ? problems.title : undefined)}
	<div class="rows" bind:this={list} role="group" aria-label={$t('form.bookmarkLinks')}>
		{#each rows as row, i (row.key)}
			{@const n = i + 1}
			<fieldset data-row={row.key}>
				<legend>{$t('form.bookmarkN', { n })}</legend>
				<label>
					{$t('form.label')}
					<input
						bind:value={row.label}
						maxlength="120"
						aria-invalid={!!problemOf(i, 'label')}
						aria-describedby="err-{row.key}-label"
					/>
				</label>
				{@render error(`err-${row.key}-label`, problemOf(i, 'label'))}
				<label>
					{$t('form.url')}
					<input
						bind:value={row.url}
						type="url"
						inputmode="url"
						placeholder="http://"
						aria-invalid={!!problemOf(i, 'url')}
						aria-describedby="err-{row.key}-url"
					/>
				</label>
				{@render error(`err-${row.key}-url`, problemOf(i, 'url'))}
				<label>
					{$t('form.icon')}
					<input
						bind:value={row.icon}
						aria-invalid={!!problemOf(i, 'icon')}
						aria-describedby="err-{row.key}-icon"
					/>
				</label>
				{@render error(`err-${row.key}-icon`, problemOf(i, 'icon'))}
				<div class="tools">
					<button
						type="button"
						data-action="up"
						disabled={i === 0}
						aria-label={$t('form.moveLinkUp', { n })}
						title={$t('form.moveLinkUp', { n })}
						onclick={() => move(i, -1)}
					>
						↑
					</button>
					<button
						type="button"
						data-action="down"
						disabled={i === rows.length - 1}
						aria-label={$t('form.moveLinkDown', { n })}
						title={$t('form.moveLinkDown', { n })}
						onclick={() => move(i, 1)}
					>
						↓
					</button>
					<button type="button" data-action="remove" onclick={() => remove(i)}>
						{$t('form.removeLink', { n })}
					</button>
				</div>
			</fieldset>
		{/each}
	</div>
	{@render error('err-links', touched ? problems.links : undefined)}
	<p class="add">
		<button type="button" data-action="add" disabled={full} onclick={add}>
			{$t('form.addLink')}
		</button>
		{#if full}<span class="hint" role="status">{$t('form.maxLinks', { max: MAX_LINKS })}</span>{/if}
	</p>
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
	.rows {
		display: grid;
		gap: 0.5rem;
		max-height: 45vh;
		margin-bottom: 0.5rem;
		overflow-y: auto;
	}
	fieldset {
		margin: 0;
		padding: 0.5rem 0.75rem 0.25rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
	}
	legend {
		padding: 0 0.25rem;
		font-size: 0.8125rem;
		color: var(--muted);
	}
	.tools {
		display: flex;
		gap: 0.5rem;
		margin-bottom: 0.5rem;
	}
	.tools [data-action='remove'] {
		margin-left: auto;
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
